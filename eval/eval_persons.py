"""Checks mood, family and mentioned family members from one LLM call, the way the app will ask."""

import json
import os
import sys
import time
import urllib.request
from pathlib import Path

OLLAMA = os.environ.get("OLLAMA_URL", "http://localhost:11434")
HERE = Path(__file__).parent

RELATIONS = [
    "vater",
    "mutter",
    "sohn",
    "tochter",
    "kind",
    "bruder",
    "schwester",
    "partner",
    "grossvater",
    "grossmutter",
    "urgrossvater",
    "urgrossmutter",
    "ururgrossvater",
    "ururgrossmutter",
    "enkel",
    "enkelin",
    "onkel",
    "tante",
    "cousin",
    "cousine",
    "neffe",
    "nichte",
    "schwiegervater",
    "schwiegermutter",
    "schwager",
    "schwaegerin",
    "haustier",
    "sonstige",
]

SCHEMA = {
    "type": "object",
    "properties": {
        "mood": {"type": "string", "enum": ["positiv", "negativ", "informativ"]},
        "family": {"type": "boolean"},
        "persons": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "mention": {"type": "string"},
                    "name": {"type": ["string", "null"]},
                    "relation": {"type": "string", "enum": RELATIONS},
                },
                "required": ["mention", "name", "relation"],
            },
        },
    },
    "required": ["mood", "family", "persons"],
}

PROMPT = """Du ordnest gesprochene Tagebucheinträge ein. Der Sprecher ist "ich".

mood – welche Gefühlslage überwiegt:
- positiv: erfreuliches, schönes oder erleichterndes Erlebnis
- negativ: belastendes, trauriges, ärgerliches oder beängstigendes Erlebnis
- informativ: sachliche Information oder Notiz für später, ohne deutliche Gefühlslage

family – betrifft der Eintrag die eigene Familie (auch Vorfahren und Haustiere der Familie)? Freunde, Kollegen, Nachbarn, Vorgesetzte zählen nicht.

persons – alle erwähnten Familienmitglieder (keine Freunde, Kollegen, Nachbarn), jeweils:
- mention: wie sie im Text genannt werden
- name: Vorname, falls genannt, sonst null
- relation: Beziehung zum Sprecher ("ich"). Achtung: "Oma" aus Sicht eines Kindes des Sprechers ist die mutter oder schwiegermutter des Sprechers.

Eintrag:
{text}"""


def classify(model, text):
    req = urllib.request.Request(
        OLLAMA + "/api/chat",
        json.dumps(
            {
                "model": model,
                "messages": [{"role": "user", "content": PROMPT.format(text=text)}],
                "format": SCHEMA,
                "stream": False,
                "think": False,
                "keep_alive": "5m",
                "options": {"temperature": 0},
            }
        ).encode(),
        {"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req, timeout=300) as r:
        return json.loads(json.load(r)["message"]["content"])


def match_persons(gold, pred):
    """Greedy match; returns (missed required gold, unmatched predictions, wrong names)."""
    left = list(pred)
    missed, wrong_names = [], []
    for g in sorted(gold, key=lambda g: g.get("optional", False)):
        hit = next((p for p in left if p["relation"] in g["rel"]), None)
        if hit is None:
            if not g.get("optional"):
                missed.append(g)
            continue
        left.remove(hit)
        if g.get("name") and g["name"].lower() not in (hit["name"] or "").lower():
            wrong_names.append((g["name"], hit["name"]))
    return missed, left, wrong_names


def main():
    model = sys.argv[1] if len(sys.argv) > 1 else "qwen3.5:4b"
    entries = [
        json.loads(l)
        for l in (HERE / "testset.jsonl").read_text().splitlines()
        if l.strip()
    ]
    classify(model, "Warmup.")
    rows, t0 = [], time.perf_counter()
    for e in entries:
        t = time.perf_counter()
        out = classify(model, e["text"])
        secs = time.perf_counter() - t
        missed, extra, wrong = match_persons(e["persons"], out["persons"])
        rows.append(
            {
                "id": e["id"],
                "out": out,
                "secs": secs,
                "missed": missed,
                "extra": extra,
                "wrong_names": wrong,
                "mood_ok": out["mood"] == e["mood"],
                "family_ok": out["family"] == e["family"],
            }
        )
    n = len(rows)
    required = sum(1 for e in entries for g in e["persons"] if not g.get("optional"))
    missed = sum(len(r["missed"]) for r in rows)
    extra = sum(len(r["extra"]) for r in rows)
    perfect = sum(
        r["mood_ok"]
        and r["family_ok"]
        and not r["missed"]
        and not r["extra"]
        and not r["wrong_names"]
        for r in rows
    )
    print(
        f"{model}: Stimmung {sum(r['mood_ok'] for r in rows)}/{n}  Familie {sum(r['family_ok'] for r in rows)}/{n}  "
        f"Personen gefunden {required - missed}/{required}  überzählig {extra}  "
        f"falsche Namen {sum(len(r['wrong_names']) for r in rows)}  Einträge komplett richtig {perfect}/{n}  "
        f"Ø {(time.perf_counter() - t0) / n:.2f}s"
    )
    for r in rows:
        if (
            not (r["mood_ok"] and r["family_ok"])
            or r["missed"]
            or r["extra"]
            or r["wrong_names"]
        ):
            print(
                f"  #{r['id']}: mood={r['out']['mood']} family={r['out']['family']} "
                f"fehlt={[g['rel'][0] for g in r['missed']]} "
                f"extra={[(p['mention'], p['relation']) for p in r['extra']]} namen={r['wrong_names']}"
            )
    (HERE / f"results_persons_{model.replace(':', '_')}.json").write_text(
        json.dumps(rows, indent=1, ensure_ascii=False)
    )


if __name__ == "__main__":
    main()
