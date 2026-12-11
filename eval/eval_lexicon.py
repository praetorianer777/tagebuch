"""Variant: the LLM only finds family mentions, a kinship lexicon maps them to relations.

Mentions the lexicon cannot resolve get relation "unbekannt" and are counted as
"to confirm" instead of wrong, because the app asks the user about them anyway.
"""

import json
import re
import sys
import time
import urllib.request

from eval_persons import HERE, OLLAMA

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
                },
                "required": ["mention", "name"],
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

persons – jedes erwähnte Familienmitglied und Haustier der Familie einmal. Freunde, Kollegen, Nachbarn, Ärzte und Vereinskameraden gehören NICHT dazu.
- mention: die Erwähnung genau wie im Text, mit Verwandtschaftswort, z. B. "Tante Inge", "Opa", "meine Frau", "unser Hund Bello"
- name: Vorname, falls im Text genannt, sonst null

Eintrag:
{text}"""

ANCESTORS = {
    "oma": "grossmutter",
    "großmutter": "grossmutter",
    "opa": "grossvater",
    "großvater": "grossvater",
}
LEXICON = [
    (r"\b(papa|vater|vati|papas)\b", "vater"),
    (r"\b(mama|mutter|mutti|mamas)\b", "mutter"),
    (r"\bschwiegermutter\b", "schwiegermutter"),
    (r"\bschwiegervater\b", "schwiegervater"),
    (r"\bschwägerin\b", "schwaegerin"),
    (r"\bschwager\b", "schwager"),
    (r"\bsohn\b", "sohn"),
    (r"\btochter\b", "tochter"),
    (r"\bkinder?\b", "kind"),
    (r"\bbruder\b", "bruder"),
    (r"\bschwester\b", "schwester"),
    (r"\b(meine frau|mein mann|ehefrau|ehemann|partnerin|partner)\b", "partner"),
    (r"\btante\b", "tante"),
    (r"\bonkel\b", "onkel"),
    (r"\bcousine\b", "cousine"),
    (r"\bcousin\b", "cousin"),
    (r"\bneffe\b", "neffe"),
    (r"\bnichte\b", "nichte"),
    (r"\benkelin\b", "enkelin"),
    (r"\benkel\b", "enkel"),
    (r"\b(hund|katze|kater|hündin|pferd|kaninchen)\b", "haustier"),
]


def relation_of(mention):
    m = mention.lower()
    if re.match(r"^(ihre?|seine?|deren|dessen)\b", m):
        return "unbekannt"
    hit = re.search(r"\b((?:ur-?)*)(oma|opa|großmutter|großvater)\b", m)
    if hit:
        return (
            "ur" * hit.group(1).replace("-", "").count("ur") + ANCESTORS[hit.group(2)]
        )
    for pattern, rel in LEXICON:
        if re.search(pattern, m):
            return rel
    return "unbekannt"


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
        out = json.loads(json.load(r)["message"]["content"])
    for p in out["persons"]:
        p["relation"] = relation_of(p["mention"])
    return out


def score(gold, pred):
    """Returns (correct, to_confirm, missed, wrong) for the required gold persons, plus extra predictions."""
    left = list(pred)
    correct, confirm, missed = 0, 0, []
    for g in sorted(gold, key=lambda g: g.get("optional", False)):
        hit = next((p for p in left if p["relation"] in g["rel"]), None)
        if hit is None and g.get("name"):
            hit = next(
                (
                    p
                    for p in left
                    if g["name"].lower() in (p["name"] or p["mention"]).lower()
                ),
                None,
            )
        if hit is None:
            hit = next((p for p in left if p["relation"] == "unbekannt"), None)
        if hit is None:
            if not g.get("optional"):
                missed.append(g["rel"][0])
            continue
        left.remove(hit)
        if g.get("optional"):
            continue
        if hit["relation"] in g["rel"]:
            correct += 1
        elif hit["relation"] == "unbekannt":
            confirm += 1
        else:
            missed.append(f"{g['rel'][0]}≠{hit['relation']}")
    return correct, confirm, missed, left


def main():
    model = sys.argv[1] if len(sys.argv) > 1 else "qwen3.5:4b"
    entries = [
        json.loads(l)
        for l in (HERE / "testset.jsonl").read_text().splitlines()
        if l.strip()
    ]
    classify(model, "Warmup.")
    t0 = time.perf_counter()
    tot = {"correct": 0, "confirm": 0, "wrong": 0, "extra": 0, "mood": 0, "family": 0}
    rows = []
    for e in entries:
        out = classify(model, e["text"])
        correct, confirm, missed, extra = score(e["persons"], out["persons"])
        tot["correct"] += correct
        tot["confirm"] += confirm
        tot["wrong"] += len(missed)
        tot["extra"] += len(extra)
        tot["mood"] += out["mood"] == e["mood"]
        tot["family"] += out["family"] == e["family"]
        rows.append({"id": e["id"], "out": out})
        if missed or extra:
            print(
                f"  #{e['id']}: falsch/fehlt={missed} extra={[(p['mention'], p['relation']) for p in extra]}"
            )
    required = sum(1 for e in entries for g in e["persons"] if not g.get("optional"))
    n = len(entries)
    print(
        f"{model} + Lexikon: Stimmung {tot['mood']}/{n}  Familie {tot['family']}/{n}  "
        f"Personen richtig {tot['correct']}/{required}  zu bestätigen {tot['confirm']}  "
        f"falsch/fehlt {tot['wrong']}  überzählig {tot['extra']}  Ø {(time.perf_counter() - t0) / n:.2f}s"
    )
    (HERE / f"results_lexicon_{model.replace(':', '_')}.json").write_text(
        json.dumps(rows, indent=1, ensure_ascii=False)
    )


if __name__ == "__main__":
    main()
