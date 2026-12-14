"""Local module imports resolved at compile time.

The compiler searches the entry file's directory first, so `greetings` is the
sibling module in this folder, not a module from the host Python installation.
"""

import greetings
from greetings import VERSION, greet

print(greetings.greet("Scute"))
print(greet("Ada"))
print(VERSION)
