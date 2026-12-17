# Hybrid search with permissions, seen from OpenSearch

`openarch query --semantic "<question>" --keywords "<words>"` runs a hybrid search. Hyland OpenArch
sends one OpenSearch `hybrid` query with two parts: a kNN search on the passage vectors, and a
full-text `match` on the passage text. A search pipeline with the `score-ranker-processor` fuses the
two rankings with reciprocal rank fusion (RRF). The permission filter of the user is inside both
parts, so each user gets only the passages of the documents they may read.

This example shows it on a laptop: one hybrid query gives a different answer to each user, and the
request bodies that OpenSearch receives differ only in the list of principals of that filter.

## The documents

Three synthetic documents, one load plan each, in [plans/](plans/):

| Plan | Document | Folder | Who may read it |
| --- | --- | --- | --- |
| `hr-equipment-requests-2027.json` | Equipment requests 2027 (REQ-2291 to REQ-2315) | `/Demo/HR` | alice (group demo-hr) |
| `finance-purchase-orders-2027.json` | Purchase orders 2027 (PO-48213 to PO-48252), each one names the request it pays for | `/Demo/Finance` | bob (group demo-finance) |
| `public-help-desk-notes.json` | Help desk notes (INC-7340 to INC-7368) | `/Demo/Public` | every user, carol too |

The passages are alike on purpose: eight purchase orders that differ mostly in their codes. A vector
search finds the right topic but often not the right code. The keyword part finds the code.

## Requirements

- Docker Desktop with Docker Model Runner enabled, with host TCP access (`docker desktop enable model-runner --tcp 12434`)
- `openarch` on your `PATH`, or `OPENARCH=/path/to/openarch`
- The embedding model: `docker model pull ai/mxbai-embed-large`
- `python3`

## Run

```
./run.sh
PORT=<free port> ./run.sh
KEEP=1 ./run.sh
```

`run.sh` makes a new demo workspace in a temp folder, loads the plans, turns on the OpenSearch
request slow log, and runs three checks. It deletes the stack at the end, unless `KEEP=1`.
To run the same demo by hand, one step at a time, see [STEPS.md](STEPS.md).

1. The same hybrid query as alice, bob and carol: alice gets the equipment request, bob the
   purchase order that pays for it, carol only the help desk notes.
2. Bob asks "Which purchase order pays for REQ-<n>?" for the eight requests: with vector search
   only, then with `--keywords "REQ-<n>"`, then with `--keywords "<n>"`.
3. The two request bodies that OpenSearch got for alice and bob, compared field by field.

Output of one run (CLI for OpenArch 0.13.1, Hyland OpenArch 1.0.90, `ai/mxbai-embed-large`):

```
== same hybrid query, three users: --semantic "docking stations for the new hires" --keywords 2303
alice: Equipment request REQ-2303. Request for 15 docking stations for the new hires of the first
bob: Purchase order PO-48236. Supplier: Kestrel Office Supply. Items: 15 docking stations, mode
carol: Help desk note INC-7344. A new laptop shows no picture on the KS-27 monitor. Fix: use the 

== bob: "Which purchase order pays for REQ-<n>?", is the right purchase order first?
vector only:                       4 of 8
hybrid, --keywords "REQ-<n>":      6 of 8   ("req" is in every passage)
hybrid, --keywords "<n>":          8 of 8

== the two request bodies that OpenSearch got for alice and bob (same query)
query: hybrid with 2 parts, kNN k=10, pagination_depth=10
permission filter (terms on sys_racl): 2 copies, one in each part of the query
differs: query.hybrid.queries[0].knn.sysembed_vector.filter.bool.filter[1].bool.must[0].constant_score.filter.terms.sys_racl
  first:  ['u:b2403d8e-05ba-494e-ac3b-a8722efd29ce', '__Everyone__', 'g:8d6542c9-50e9-4027-aa10-2cfb2179413f', 'g:c3ac7f23-77a3-483f-86b6-df89c89bb05a']
  second: ['u:3829dbcc-efed-4fe8-97f7-4d98001f6f8f', '__Everyone__', 'g:8d6542c9-50e9-4027-aa10-2cfb2179413f', 'g:1c1d9383-ad6e-45b2-a1d7-9f53c2ecf6f4']
differs: query.hybrid.queries[1].bool.filter[0].bool.filter[1].bool.must[0].constant_score.filter.terms.sys_racl
  first:  ['u:b2403d8e-05ba-494e-ac3b-a8722efd29ce', '__Everyone__', 'g:8d6542c9-50e9-4027-aa10-2cfb2179413f', 'g:c3ac7f23-77a3-483f-86b6-df89c89bb05a']
  second: ['u:3829dbcc-efed-4fe8-97f7-4d98001f6f8f', '__Everyone__', 'g:8d6542c9-50e9-4027-aa10-2cfb2179413f', 'g:1c1d9383-ad6e-45b2-a1d7-9f53c2ecf6f4']

PASS: one hybrid query, a different answer for each user, and the bodies differ only in the principals. CLI for OpenArch 0.13.1, Hyland OpenArch 1.0.90.
```

## What the numbers say

- A vector search alone ranks the purchase orders by meaning. The codes add little to the
  meaning, so the right one is first only some of the time.
- `--keywords` takes a space-separated list of words. Hyland OpenArch sends it as a `match` query
  with the OR operator. The text analyzer splits `REQ-2291` into `req` and `2291`, and every
  purchase order has `req` in it. So the keyword part matches every passage. RRF adds `1 / (60 + rank)`
  from each part, and a passage that is high in both lists can beat the one with the right number.
  Send the rare words only: `--keywords "2291"`.
- The fusion depth (`pagination_depth`) of the hybrid query is the `--limit`. With a small limit,
  passages that only one part finds get the same score, and the order between them is not stable.
- Scores are RRF values, about 0.033 at most with two parts, not similarities.

## The OpenSearch side

The script reads the bodies from the request slow log (`cluster.search.request.slowlog.threshold.trace`
set to `0ms`, as a transient setting) with `docker logs`, and [bodies.py](bodies.py) replaces each
vector with its length. Print the last body:

```
docker logs <opensearch container> 2>&1 | python3 bodies.py
```

To look at the index and the pipeline yourself, make a workspace with OpenSearch and Dashboards
published on this machine:

```
openarch init --dir oa-hybrid --expose opensearch --with dashboards --memory 8g --non-interactive
```

Log in to Dashboards on http://localhost:5601 as `admin`, with `OPENSEARCH_ADMIN_PASSWORD` from
`oa-hybrid/.env.local`. In Dev Tools:

```
GET _search/pipeline/rrf_pipeline
GET nuxeo_embeddings/_mapping
```

The vectors are in the index `nuxeo_embeddings` (the index names come from the Nuxeo code base of
the engine). Each passage is its own document, with a copy of the permission field `sys_racl` of its
document. OpenSearch on port 9200 is plain HTTP: keep it on this machine.

## Limits

- The permission filter is built by Hyland OpenArch, not by the OpenSearch security plugin.
  The OpenSearch `admin` user sees every passage.
- The access comes from the folder, not from the plan.
- The checks run on fixed access entries. The script changes no access while it runs.
