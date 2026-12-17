# Hybrid search with permissions: step by step

`run.sh` does everything in one go. This page runs the same demo by hand, one step at a time, so you
can look at each part: the users, the load, the three answers, and what OpenSearch receives.

The CLI for OpenArch is an AlfrescoLabs project. It is not an official Hyland product, and Hyland
does not officially support it.

The commands are for a bash or zsh shell. All data is synthetic.

## 1. Install the CLI for OpenArch

macOS or Linux, with Homebrew:

```
brew install AlfrescoLabs/tap/openarch
```

Windows, with Scoop:

```
scoop bucket add alfrescolabs https://github.com/AlfrescoLabs/scoop-bucket
scoop install openarch
```

Check the version:

```
openarch version
```

These steps were checked with CLI for OpenArch 0.16.0 and Hyland OpenArch 1.0.90 (the CLI default).

## 2. Get the embedding model

Turn on Docker Model Runner with host TCP access, and pull the model:

```
docker desktop enable model-runner --tcp 12434
docker model pull ai/mxbai-embed-large
```

## 3. Get the example

```
git clone --depth 1 https://github.com/AlfrescoLabs/openarch-cli.git
cd openarch-cli/examples/hybrid
export WS=$HOME/oa-hybrid
```

`WS` is the workspace folder. The containers are named after it: `oa-hybrid-opensearch-1`, and so on.

## 4. Start Hyland OpenArch with the demo users

```
openarch init --dir $WS --context-name hybrid --expose opensearch --with dashboards --memory 8g --non-interactive
openarch demo users --dir $WS
openarch up --dir $WS
openarch demo load --dir $WS
```

- `init` makes the workspace. `--expose opensearch` publishes OpenSearch on port 9200, and
  `--with dashboards` adds OpenSearch Dashboards on port 5601. Both listen on this machine only.
  OpenSearch on 9200 is plain HTTP, so `init` prints a warning. That is expected for a local demo.
- `demo users` adds alice (group demo-hr), bob (group demo-finance) and carol (no extra group),
  with a context for each one: `hybrid-alice`, `hybrid-bob`, `hybrid-carol`. Run it before `up`:
  Hyland OpenArch reads its users at startup.
- `up` starts the stack. Hyland OpenArch is on http://localhost:8080.
- `demo load` makes the folders `/Demo/HR`, `/Demo/Finance` and `/Demo/Public` and sets who may
  read each one.

The users and their groups:

```
openarch users list --dir $WS
```

## 5. Turn on the OpenSearch request log

This makes OpenSearch log the body of every search request. Step 9 reads it.

```
docker exec oa-hybrid-opensearch-1 sh -c 'printf "user = \"openarch:%s\"\n" "$(cat /run/secrets/opensearch_app_password)" |
  curl -fsS -K - -X PUT http://localhost:9200/_cluster/settings -H "Content-Type: application/json" \
  -d "{\"transient\":{\"cluster.search.request.slowlog.threshold.trace\":\"0ms\",\"cluster.search.request.slowlog.level\":\"TRACE\"}}"'
```

The answer starts with `{"acknowledged":true`. The setting is transient: it is gone after a restart.

## 6. Load the documents

Three synthetic documents, one load plan each, in [plans/](plans/): HR equipment requests, finance
purchase orders, and public help desk notes. Each document gets the access of its folder.

```
openarch load plans/ --dir $WS
```

`load` splits each document into passages, computes a vector for each passage with the local model,
and stores them in Hyland OpenArch. The vectors can be searched about a second after the load ends.

## 7. Same query, three users

```
openarch query --semantic "docking stations for the new hires" --keywords 2303 --context hybrid-alice --limit 3
openarch query --semantic "docking stations for the new hires" --keywords 2303 --context hybrid-bob --limit 3
openarch query --semantic "docking stations for the new hires" --keywords 2303 --context hybrid-carol --limit 3
```

The first line of each answer:

```
alice: Equipment request REQ-2303. Request for 15 docking stations for the...
bob:   Purchase order PO-48236. Supplier: Kestrel Office Supply. Items: 15...
carol: Help desk note INC-7344. A new laptop shows no picture on the KS-27...
```

Alice gets the HR request, bob the purchase order that pays for it, and carol only the public help
desk notes. Each line starts with the score (an RRF value, about 0.033 at most) and the document id.

## 8. Look inside OpenSearch

Get the Dashboards password:

```
sed -n 's/^OPENSEARCH_ADMIN_PASSWORD=//p' $WS/.env.local
```

Open http://localhost:5601, log in as `admin`, and go to Dev Tools. Send each request with
Ctrl+Enter (Cmd+Enter on macOS).

The search pipeline that fuses the two parts of a hybrid query:

```
GET _search/pipeline/rrf_pipeline
```

It has a `score-ranker-processor` with the `rrf` technique (reciprocal rank fusion).

The two fields that matter in the passage index:

```
GET nuxeo_embeddings/_mapping/field/sysembed_vector,sys_racl
```

`sysembed_vector` is the vector of the passage (`knn_vector`, 1024 dimensions). `sys_racl` is the
list of principals that may read it (`keyword`). Each passage is its own OpenSearch document, with a
copy of the `sys_racl` of its document. The index names come from the Nuxeo code base of the engine.

The principals in the document index:

```
GET nuxeo/_search
{
  "size": 0,
  "aggs": { "principals": { "terms": { "field": "sys_racl", "size": 50 } } }
}
```

`g:<id>` is a group and `u:<id>` is a user. The ids are in `$WS/config/users.yml`.

The `admin` user of OpenSearch sees every passage. The permission filter is added by Hyland
OpenArch, not by the OpenSearch security plugin.

## 9. The request bodies that OpenSearch received

Run one query as alice and one as bob, then compare the two bodies in the OpenSearch log.
[bodies.py](bodies.py) reads the log and replaces each vector with its length.

```
for u in alice bob; do openarch query --semantic "Which purchase order pays for REQ-2291?" --keywords 2291 --context hybrid-$u --limit 10 >/dev/null; done
docker logs oa-hybrid-opensearch-1 2>&1 | python3 bodies.py --diff
```

The result:

```
query: hybrid with 2 parts, kNN k=10, pagination_depth=10
permission filter (terms on sys_racl): 2 copies, one in each part of the query
differs: query.hybrid.queries[0].knn.sysembed_vector.filter...terms.sys_racl
differs: query.hybrid.queries[1].bool.filter[0]...terms.sys_racl
```

The query is one OpenSearch `hybrid` query with two parts: a kNN search on the vectors and a
full-text `match` on the passage text. The same permission filter is inside both parts. The two
bodies differ only in the list of principals.

To read the whole last body:

```
docker logs oa-hybrid-opensearch-1 2>&1 | python3 bodies.py | less
```

In `less`, type `/sys_racl` to find the filter in the kNN part, `n` for the one in the keyword part,
and `q` to quit.

## 10. Many sources

This demo has one source: the documents loaded with the CLI. To ingest content from Alfresco, Nuxeo,
CMIS repositories, file shares and more into one Hyland OpenArch, each with the permissions of its
source, see [App for OpenArch](https://github.com/AlfrescoLabs/openarch-app). App for OpenArch is
also an AlfrescoLabs project, not an official Hyland product.

## 11. Clean up

```
openarch clean --dir $WS --yes
```

This removes the containers and volumes of the workspace. The workspace folder and the four
contexts stay. To remove them too:

```
for c in hybrid-alice hybrid-bob hybrid-carol hybrid; do openarch config delete $c --yes; done
rm -rf $WS
```
