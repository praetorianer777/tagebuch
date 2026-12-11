"""Compares Ollama decision models against a plain LLM with a JSON schema on testset.jsonl."""

import json
import os
import sys
import time
import urllib.request
from pathlib import Path

OLLAMA = os.environ.get("OLLAMA_URL", "http://localhost:11434")
HERE = Path(__file__).parent

MOOD_CRITERIA = {
    "positiv": "Erfreuliches, schönes oder erleichterndes Erlebnis; überwiegend gute Gefühle",
    "negativ": "Belastendes, trauriges, ärgerliches oder beängstigendes Erlebnis; überwiegend schlechte Gefühle",
    "informativ": "Sachliche Information oder Notiz für später, ohne deutliche Gefühlslage",
}
MOOD_INSTR = (
    "Ordne diesen gesprochenen Tagebucheintrag ein: Welche Gefühlslage überwiegt?"
)
FAMILY_INSTR = (
    "Betrifft der Eintrag die eigene Familie (Eltern, Kinder, Partner, Geschwister, "
    "Großeltern, Vorfahren, Tanten, Onkel, Cousins, Haustiere der Familie)? "
    "Freunde, Kollegen und Nachbarn zählen nicht."
)


def post(path, body):
    req = urllib.request.Request(
        OLLAMA + path, json.dumps(body).encode(), {"Content-Type": "application/json"}
    )
    with urllib.request.urlopen(req, timeout=600) as r:
        return json.load(r)


def decide(model, text, reverse=False):
    crit = dict(reversed(MOOD_CRITERIA.items())) if reverse else MOOD_CRITERIA
    res = post(
        "/v1/systemone",
        {
            "model": model,
            "state": text,
            "keep_alive": "10m",
            "questions": {
                "mood": {
                    "type": "choice",
                    "instructions": MOOD_INSTR,
                    "criteria": crit,
                },
                "family": {"type": "noul", "instructions": FAMILY_INSTR},
            },
        },
    )
    a = res["answers"]
    return {
        "mood": a["mood"]["choice"],
        "mood_p": a["mood"]["probabilities"],
        "mood_conf": a["mood"]["confidence"],
        "family": a["family"]["noul"] >= 0.5,
        "family_p": a["family"]["noul"],
    }


def chat(model, text):
    schema = {
        "type": "object",
        "properties": {
            "mood": {"type": "string", "enum": list(MOOD_CRITERIA)},
            "family": {"type": "boolean"},
        },
        "required": ["mood", "family"],
    }
    crit = "\n".join(f"- {k}: {v}" for k, v in MOOD_CRITERIA.items())
    prompt = (
        f"{MOOD_INSTR}\n{crit}\n\n{FAMILY_INSTR}\n\n"
        f"Eintrag:\n{text}\n\nAntworte als JSON mit den Feldern mood und family."
    )
    res = post(
        "/api/chat",
        {
            "model": model,
            "messages": [{"role": "user", "content": prompt}],
            "format": schema,
            "stream": False,
            "think": False,
            "keep_alive": "10m",
            "options": {"temperature": 0},
        },
    )
    out = json.loads(res["message"]["content"])
    return {"mood": out["mood"], "family": bool(out["family"])}


def main():
    entries = [
        json.loads(l)
        for l in (HERE / "testset.jsonl").read_text().splitlines()
        if l.strip()
    ]
    runs = sys.argv[1:] or [
        "decide:tev1:0.8b",
        "decide:tev1:4b",
        "decide:nimble",
        "chat:qwen3.5:4b",
    ]
    results = {}
    for run in runs:
        kind, model = run.split(":", 1)
        rows = []
        if kind == "decide":
            decide(model, "Warmup.")
        else:
            chat(model, "Warmup.")
        t0 = time.perf_counter()
        for e in entries:
            t = time.perf_counter()
            r = decide(model, e["text"]) if kind == "decide" else chat(model, e["text"])
            r["secs"] = time.perf_counter() - t
            if kind == "decide":
                r["mood_reversed"] = decide(model, e["text"], reverse=True)["mood"]
            rows.append(
                {"id": e["id"], "gold_mood": e["mood"], "gold_family": e["family"], **r}
            )
        total = time.perf_counter() - t0
        mood_ok = sum(r["mood"] == r["gold_mood"] for r in rows)
        fam_ok = sum(r["family"] == r["gold_family"] for r in rows)
        both_ok = sum(
            r["mood"] == r["gold_mood"] and r["family"] == r["gold_family"]
            for r in rows
        )
        avg = sum(r["secs"] for r in rows) / len(rows)
        flips = (
            sum(r["mood"] != r["mood_reversed"] for r in rows)
            if kind == "decide"
            else None
        )
        results[run] = {
            "rows": rows,
            "mood_ok": mood_ok,
            "family_ok": fam_ok,
            "both_ok": both_ok,
            "avg_secs": avg,
            "order_flips": flips,
        }
        print(
            f"{run:22} Stimmung {mood_ok}/{len(rows)}  Familie {fam_ok}/{len(rows)}  "
            f"beides {both_ok}/{len(rows)}  Ø {avg:.2f}s  Reihenfolge-Flips {flips}  (gesamt {total:.0f}s)",
            flush=True,
        )
        post(
            "/api/generate", {"model": model, "keep_alive": 0}
        ) if kind == "chat" else None
    out = HERE / os.environ.get("RESULTS", "results.json")
    existing = json.loads(out.read_text()) if out.exists() else {}
    existing.update(results)
    out.write_text(json.dumps(existing, indent=1, ensure_ascii=False))


if __name__ == "__main__":
    main()
