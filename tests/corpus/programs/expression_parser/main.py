"""A recursive-descent arithmetic expression parser with a match-based evaluator.

The tokenizer scans integers and operators by hand, the parser builds nested
tuples with precedence and unary minus, and `evaluate` dispatches with
structural pattern matching. Errors carry source positions and are caught by
the test driver.
"""


class ParseError(Exception):
    def __init__(self, position, message):
        super().__init__(f"at {position}: {message}")
        self.position = position
        self.message = message


def tokenize(text):
    tokens = []
    index = 0
    while index < len(text):
        character = text[index]
        if character == " ":
            index += 1
        elif character in "0123456789":
            digits = ""
            while index < len(text) and text[index] in "0123456789":
                digits += text[index]
                index += 1
            tokens.append(("number", int(digits), index))
        elif character in "+-*/()":
            tokens.append((character, character, index + 1))
            index += 1
        else:
            raise ParseError(index + 1, "unexpected character " + character)
    return tokens


class Parser:
    def __init__(self, tokens):
        self.tokens = tokens
        self.cursor = 0

    def peek(self):
        if self.cursor >= len(self.tokens):
            return None
        return self.tokens[self.cursor]

    def advance(self):
        token = self.peek()
        self.cursor += 1
        return token

    def parse(self):
        if self.peek() is None:
            raise ParseError(1, "empty expression")
        node = self.parse_sum()
        if self.peek() is not None:
            token = self.peek()
            raise ParseError(token[2], "unexpected token " + str(token[1]))
        return node

    def parse_sum(self):
        node = self.parse_product()
        while True:
            token = self.peek()
            if token is not None and token[0] in ["+", "-"]:
                self.advance()
                node = ("bin", token[0], node, self.parse_product())
            else:
                return node

    def parse_product(self):
        node = self.parse_unary()
        while True:
            token = self.peek()
            if token is not None and token[0] in ["*", "/"]:
                self.advance()
                node = ("bin", token[0], node, self.parse_unary())
            else:
                return node

    def parse_unary(self):
        token = self.peek()
        if token is not None and token[0] == "-":
            self.advance()
            return ("neg", self.parse_unary())
        return self.parse_atom()

    def parse_atom(self):
        token = self.peek()
        if token is None:
            raise ParseError(1, "unexpected end of input")
        if token[0] == "number":
            self.advance()
            return ("num", token[1])
        if token[0] == "(":
            self.advance()
            node = self.parse_sum()
            closing = self.peek()
            if closing is None or closing[0] != ")":
                raise ParseError(token[2], "missing closing parenthesis")
            self.advance()
            return node
        raise ParseError(token[2], "unexpected token " + str(token[1]))


def evaluate(node):
    match node:
        case ("num", value):
            return value
        case ("neg", operand):
            return -evaluate(operand)
        case ("bin", operator, left, right):
            a = evaluate(left)
            b = evaluate(right)
            if operator == "+":
                return a + b
            if operator == "-":
                return a - b
            if operator == "*":
                return a * b
            return a / b
        case _:
            raise ValueError("unknown node")


def format_ast(node):
    match node:
        case ("num", value):
            return str(value)
        case ("neg", operand):
            return "(-" + format_ast(operand) + ")"
        case ("bin", operator, left, right):
            return "(" + format_ast(left) + " " + operator + " " + format_ast(right) + ")"
    return "?"


expressions = [
    "1 + 2 * 3",
    "(1 + 2) * 3",
    "20 - 4 - 3",
    "2 * (3 + 4) * 5",
    "-7 + 10",
    "100 / 4",
    "99999999999999999999 + 1",
    "1 - -2 * -(3 + 4)",
]

for text in expressions:
    tree = Parser(tokenize(text)).parse()
    result = evaluate(tree)
    print(f"{text} => {result}")
    print("  ast:", format_ast(tree))

failures = ["1 +", "(1 + 2", "1 2", "4 $ 5", ""]
for text in failures:
    try:
        Parser(tokenize(text)).parse()
        print("unexpected success:", text)
    except ParseError as error:
        print("parse error:", repr(text), "-", error.message, "at", error.position)

try:
    tree = Parser(tokenize("8 / (3 - 3)")).parse()
    evaluate(tree)
except ZeroDivisionError as error:
    print("division error:", error)
