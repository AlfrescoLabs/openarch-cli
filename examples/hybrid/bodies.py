"""Read OpenSearch logs on stdin and show the last hybrid search request bodies.

The OpenSearch request slow log writes each search body as source[...]. This
script keeps the hybrid ones and replaces each vector with its length.

  bodies.py [N]     print the last N bodies (default 1) as JSON
  bodies.py --diff  compare the last two bodies: print every value that differs
                    and fail unless only the principals of the permission
                    filter (sys_racl) differ, in every part of the query
"""
import json
import re
import sys


def short(o):
    if isinstance(o, dict):
        return {k: (f"<{len(v)} floats>" if k == "vector" and isinstance(v, list) else short(v)) for k, v in o.items()}
    if isinstance(o, list):
        return [short(x) for x in o]
    return o


def bodies(lines):
    out = []
    for line in lines:
        if "c.s.r.slowlog" not in line or '"hybrid"' not in line:
            continue
        m = re.search(r"source\[(\{.*\})\]", line)
        if not m:
            continue
        text = m.group(1)
        # The log line may go on after the body: cut at the end of the JSON.
        body, _ = json.JSONDecoder().raw_decode(text)
        out.append(short(body))
    return out


def flat(o, path=""):
    """Yield (path, value) for each leaf. Lists of strings stay one value."""
    if isinstance(o, dict):
        for k, v in o.items():
            yield from flat(v, f"{path}.{k}" if path else k)
    elif isinstance(o, list) and not all(isinstance(x, str) for x in o):
        for i, v in enumerate(o):
            yield from flat(v, f"{path}[{i}]")
    else:
        yield path, o


def main():
    args = sys.argv[1:]
    found = bodies(sys.stdin)
    if args[:1] != ["--diff"]:
        n = int(args[0]) if args else 1
        for b in found[-n:]:
            print(json.dumps(b, indent=2))
        return 0
    if len(found) < 2:
        print("FAIL: fewer than two hybrid request bodies in the log", file=sys.stderr)
        return 1
    a, b = (dict(flat(x)) for x in found[-2:])
    hybrid = found[-1]["query"]["hybrid"]
    knn = next(iter(hybrid["queries"][0]["knn"].values()))
    print(f"query: hybrid with {len(hybrid['queries'])} parts, kNN k={knn['k']}, pagination_depth={hybrid.get('pagination_depth')}")
    racl = sorted(p for p in a if p.endswith("terms.sys_racl"))
    print(f"permission filter (terms on sys_racl): {len(racl)} copies, one in each part of the query")
    diff = sorted(p for p in set(a) | set(b) if a.get(p) != b.get(p))
    for p in diff:
        print(f"differs: {p}")
        print(f"  first:  {a.get(p)}")
        print(f"  second: {b.get(p)}")
    other = [p for p in diff if not p.endswith("terms.sys_racl")]
    if other or not diff or len(racl) < len(hybrid["queries"]):
        print("FAIL: the bodies should differ in the principals of every part, and in nothing else", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
