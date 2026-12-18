"""Offline sensitivity analysis for the saved 2 -> 10 mile Secondhand cards.
Assumes every card passes non-geographic filters. No network or identifying output.
"""
import itertools
import json
from pathlib import Path
import re


def cards(run):
    content = run["result"]["content"][0]["text"]
    pairs = re.findall(r"(?s)📍 ([^\n]+)\n[^📍]*?🆔 ([0-9]+)", content)
    assert len(pairs) == len(set(item for _, item in pairs)) > 0
    # The provider checks same-city cards first, preserving order in each group.
    pairs.sort(key=lambda pair: not pair[0].startswith("San Francisco,"))
    return [item for _, item in pairs]


def scan(order, inside, limit):
    seen, accepted = set(), set()
    for item in order:
        seen.add(item)
        if inside[item]:
            accepted.add(item)
            if len(accepted) == limit:
                break
    return seen, accepted


def summarize(series):
    return f"{min(series)}-{max(series)}" if min(series) != max(series) else str(min(series))


def main():
    base = Path(__file__).resolve().parent.parent / "2026-12-03"
    runs = json.loads((base / "secondhand-results.json").read_text())["runs"]
    points = json.loads((base / "detail-results.json").read_text())["listings"]
    for a, b in [(0, 2), (4, 5), (6, 7)]:
        assert [runs[i]["args"]["radiusMiles"] for i in (a, b)] == [2, 10]
        assert runs[a]["args"]["query"] == runs[b]["args"]["query"]
        narrow, broad = cards(runs[a]), cards(runs[b])
        print(f"sample={a} shared={len(set(narrow) & set(broad))}/{len(broad)}")

    narrow, broad = cards(runs[0]), cards(runs[2])
    distances = {p["id"]: p["distanceFromSearchCenterMiles"] for p in points}
    assert set(distances) == set(narrow)
    unknown = sorted(set(broad) - set(narrow))
    assert len(unknown) == 3
    for limit in [3, 5, 10]:
        cache, previous = scan(narrow, {k: d <= 2 for k, d in distances.items()}, limit)
        cold, warm, hits, promoted, lost_new = [], [], [], [], []
        # Enumerate every inside/outside combination for the three unseen IDs.
        for values in itertools.product([False, True], repeat=len(unknown)):
            inside = {k: d <= 10 for k, d in distances.items()} | dict(zip(unknown, values))
            checked, selected = scan(broad, inside, limit)
            cold.append(len(checked))
            warm.append(len(checked - cache))
            hits.append(len(checked & cache))
            # Experimental alternative. Does preferring cache hits hide new results?
            first = sorted(broad, key=lambda item: item not in cache)
            checked_alt, selected_alt = scan(first, inside, limit)
            promoted.append(len(checked_alt - cache))
            lost_new.append(len(selected - previous - selected_alt))
        print(f"limit={limit} first={len(cache)} followup_cold={summarize(cold)} "
              f"followup_warm={summarize(warm)} saved={summarize(hits)} "
              f"cache_first={summarize(promoted)} displaced_new={summarize(lost_new)}")


if __name__ == "__main__":
    main()
