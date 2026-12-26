# 0012: A feature lands in the terminal and the web interface together

A change that adds an operator action adds it to both interfaces in one PR. A test fails for an
action that the web interface does not have, unless a list of exemptions names it with the reason,
such as the text selection of the terminal. The rule holds from the release in which the web
interface has the features of the terminal interface.

What an action does is in `internal/core`, which imports no interface. An interface holds only
what the operator sees and presses.

Rejected: a web interface that follows later, because each gap is reasonable alone and together they
make two products.

Rejected: a second copy of the behaviour in the web handlers, because the copies then differ in the
cases that matter, such as a close that is refused after the other fields were written.
