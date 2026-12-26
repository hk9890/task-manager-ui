# 0010: taskmgr-ui keeps the agent conversations of a store on this machine

The agent window keeps the conversations of each store in one file per store under the state
directory of the app (`internal/agentsession`). The file is readable by the operator alone (0600,
in a 0700 directory). A conversation is dropped 30 days after its last turn. A save merges with the
file on disk under a file lock, so two instances on one store lose no conversation. On a file system
that has no file locks, only the saves of one process keep each other out. The memory backend and the
no-store state keep none, and a moved store loses its list.

Rejected: a doc issue in the store, because a transcript is local and personal, and a write per
turn would reach every machine that syncs the store.

Rejected: the link labels alone, because they miss a conversation on no issue, and they hold no
transcript.
