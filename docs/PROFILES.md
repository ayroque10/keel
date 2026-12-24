# Profiles (draft)

A profile is a named, tested combination of parts. Users pick a profile; they
do not assemble arbitrary combinations. This keeps the test matrix small.

| Profile     | Deployment                                    | Storage       | Isolation                           | Durability            | Status                |
| ----------- | --------------------------------------------- | ------------- | ----------------------------------- | --------------------- | --------------------- |
| `memory`    | in-process                                    | in-memory     | serializable (single writer)        | none                  | Phase 1 (test oracle) |
| `embedded`  | in-process, one file                          | B-tree        | serializable writes, snapshot reads | sync (async optional) | Phase 1               |
| `server`    | standalone process, replicas via log shipping | B-tree or LSM | snapshot                            | sync                  | Phase 2 to 4          |
| `analytics` | in-process or server                          | columnar      | snapshot, read-mostly               | async                 | Phase 4               |

Every profile will have a guarantee table in this file saying exactly what
it promises and what it does not.
