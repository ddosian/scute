"""A stack-based reverse Polish notation calculator with error reporting.

Supports integers (including big integers), the usual arithmetic operators,
stack manipulation words and precise diagnostics for malformed programs.
"""


class EvaluationError(Exception):
    def __init__(self, position, message):
        super().__init__(f"token {position}: {message}")
        self.position = position
        self.message = message


OPERATORS = ["+", "-", "*", "/", "//", "%", "**"]
WORD_OPS = ["neg", "dup", "swap", "drop", "sum"]


def evaluate(source):
    tokens = source.split()
    stack = []
    trace = []
    for index in range(len(tokens)):
        token = tokens[index]
        if token in OPERATORS:
            if len(stack) < 2:
                raise EvaluationError(index + 1, "not enough operands for " + token)
            right = stack.pop()
            left = stack.pop()
            try:
                if token == "+":
                    result = left + right
                elif token == "-":
                    result = left - right
                elif token == "*":
                    result = left * right
                elif token == "/":
                    result = left / right
                elif token == "//":
                    result = left // right
                elif token == "%":
                    result = left % right
                else:
                    result = left ** right
            except ZeroDivisionError:
                raise EvaluationError(index + 1, "division by zero") from None
            except ArithmeticError as error:
                raise EvaluationError(index + 1, "arithmetic error: " + str(error)) from None
            stack.append(result)
        elif token == "neg":
            if len(stack) < 1:
                raise EvaluationError(index + 1, "neg needs a value")
            stack.append(-stack.pop())
        elif token == "dup":
            if len(stack) < 1:
                raise EvaluationError(index + 1, "dup needs a value")
            stack.append(stack[-1])
        elif token == "swap":
            if len(stack) < 2:
                raise EvaluationError(index + 1, "swap needs two values")
            stack[-1], stack[-2] = stack[-2], stack[-1]
        elif token == "drop":
            if len(stack) < 1:
                raise EvaluationError(index + 1, "drop needs a value")
            stack.pop()
        elif token == "sum":
            total = 0
            for value in stack:
                total += value
            stack = [total]
        else:
            numeric = len(token) > 0
            for character in token:
                if character not in "0123456789":
                    numeric = False
            if not numeric:
                raise EvaluationError(index + 1, "unknown token: " + token)
            stack.append(int(token))
        trace.append(" ".join(str(value) for value in stack))
    return stack, trace


expressions = [
    "2 3 + 4 *",
    "10 3 - 2 /",
    "17 5 % 2 **",
    "2 10 ** 3 -",
    "1 2 3 sum",
    "4 dup *",
    "1 2 swap -",
    "2 70 ** 1 -",
    "5 8 + 3 dup * +",
]

for expression in expressions:
    result, trace = evaluate(expression)
    print(f"{expression} => {result}")
    print("  trace:", " | ".join(trace[-3:]))

bad_expressions = [
    "1 2 + +",
    "7 0 /",
    "3 4 $",
    "2 swap",
    "2 100000 -1 **",
]
for expression in bad_expressions:
    try:
        evaluate(expression)
    except EvaluationError as error:
        print("error:", error.message, "at", error.position)

combined = evaluate("1 2 + 3 * dup 2 / +")
print("combined stack:", combined[0])
print("combined final:", combined[0][0])

big = evaluate("123456789012345678901234567890 2 * 1 +")
print("big result:", big[0][0])
print("big digits:", len(str(big[0][0])))
