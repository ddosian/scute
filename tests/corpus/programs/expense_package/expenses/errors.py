"""Exception hierarchy for the expense package."""


class ExpenseError(Exception):
    pass


class InvalidAmount(ExpenseError):
    def __init__(self, message):
        super().__init__(message)
        self.message = message
