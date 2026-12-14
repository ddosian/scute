"""A ledger with atomic transactions, custom exceptions and cleanup.

`Ledger.post` applies one entry. `transaction` is a context manager that
restores a snapshot when the body raises, which is how a small accounting
component would keep its books consistent. Error paths and cleanup are
printed, not swallowed.
"""


class LedgerError(Exception):
    def __init__(self, message):
        super().__init__(message)
        self.message = message


class InsufficientFunds(LedgerError):
    pass


class Transaction:
    def __init__(self, ledger, label):
        self.ledger = ledger
        self.label = label
        self.snapshot = None

    def __enter__(self):
        self.snapshot = self.ledger.balance
        self.ledger.entries.append(("begin", self.label, self.snapshot))
        return self.ledger

    def __exit__(self, exc_type, exc, traceback):
        if exc_type is not None:
            self.ledger.balance = self.snapshot
            self.ledger.rolled_back += 1
            self.ledger.entries.append(("rollback", self.label, self.ledger.balance))
        else:
            self.ledger.committed += 1
            self.ledger.entries.append(("commit", self.label, self.ledger.balance))
        return False


class Ledger:
    def __init__(self):
        self.balance = 0
        self.entries = []
        self.committed = 0
        self.rolled_back = 0

    def post(self, amount):
        if self.balance + amount < 0:
            raise InsufficientFunds("balance would become negative")
        self.balance += amount
        return self.balance

    def deposit(self, amount):
        return self.post(amount)

    def withdraw(self, amount):
        return self.post(-amount)


ledger = Ledger()
print("start:", ledger.balance)

with Transaction(ledger, "opening"):
    ledger.deposit(5000)
    ledger.withdraw(1200)
print("after opening:", ledger.balance)

try:
    with Transaction(ledger, "risky"):
        ledger.deposit(300)
        ledger.withdraw(8000)
except InsufficientFunds as error:
    print("caught:", error)
    print("message:", error.message)
    print("args:", error.args)

print("after rollback:", ledger.balance)

try:
    ledger.withdraw(10000)
except LedgerError:
    print("direct withdrawal rejected")

print("final:", ledger.balance)
print("committed:", ledger.committed, "rolled back:", ledger.rolled_back)

for kind, label, balance in ledger.entries:
    print(f"  {kind} {label}: {balance}")

print("entry count:", len(ledger.entries))


def safe_transfer(source, destination, amount):
    if source.balance < amount:
        raise InsufficientFunds("not enough funds to transfer")
    source.withdraw(amount)
    destination.deposit(amount)


second = Ledger()
with Transaction(second, "seed"):
    second.deposit(1000)

try:
    safe_transfer(ledger, second, 9000)
except InsufficientFunds as error:
    print("transfer failed:", error)
finally:
    print("transfer attempt complete")

safe_transfer(ledger, second, 100)
print("source:", ledger.balance, "destination:", second.balance)
