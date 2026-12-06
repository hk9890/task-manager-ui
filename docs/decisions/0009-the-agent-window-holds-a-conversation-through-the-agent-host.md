# 0009: The agent window holds a conversation through the agent host

The agent window sends one prompt per operator action, waits for that turn, and reads its answer,
all through the agent host (`internal/agent`). It does not queue prompts and does not coordinate
several agents: the work inside a turn belongs to the agent. This is the bound that
[decision 0004](0004-a-launcher-starts-one-detached-process-and-returns-at-once.md) asks of a
launcher, held for one turn at a time.

The window refuses a prompt while the agent runs or needs you. The check reads the last agent
poll, so it can race: a prompt that reaches a running agent is queued by revier, not by the app.

Rejected: a conversation engine in the app, which queues prompts, retries them or hands work from
one agent to the next, because it recreates the orchestration that decision 0004 keeps out.

Rejected: reading the transcript files of the harness directly, because their format belongs to
the harness and changes without notice; the host is the one seam over the agents, and its answer
is the last message of the turn.
