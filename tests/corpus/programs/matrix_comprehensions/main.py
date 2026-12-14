"""Small integer matrix algebra expressed with comprehensions and generators.

Builds matrices, transposes, adds, multiplies, extracts sparse coordinates and
produces summary dictionaries using nested comprehensions.
"""


def transpose(matrix):
    rows = len(matrix)
    cols = len(matrix[0])
    return [[matrix[row][col] for row in range(rows)] for col in range(cols)]


def add(left, right):
    return [
        [left[row][col] + right[row][col] for col in range(len(left[0]))]
        for row in range(len(left))
    ]


def scale(matrix, factor):
    return [[value * factor for value in row] for row in matrix]


def multiply(left, right):
    rows = len(left)
    inner = len(right)
    cols = len(right[0])
    return [
        [
            sum(left[row][step] * right[step][col] for step in range(inner))
            for col in range(cols)
        ]
        for row in range(rows)
    ]


def identity(size):
    return [[1 if row == col else 0 for col in range(size)] for row in range(size)]


A = [[1, 2, 3], [4, 5, 6]]
B = [[7, 8], [9, 10], [11, 12]]
print("A:", A)
print("transpose A:", transpose(A))
print("B transpose:", transpose(B))
print("A * B:", multiply(A, B))
print("I3:", identity(3))
print("scaled:", scale(A, 3))
print("sum:", add([[1, 2, 3], [4, 5, 6]], A))

flat = [value for row in A for value in row]
evens = [value for value in flat if value % 2 == 0]
print("flat:", flat)
print("evens:", evens)
print("squares:", [value * value for value in flat if value > 3])
print("row sums:", [sum(row) for row in A])
print("column sums:", [sum(column) for column in transpose(A)])
print("max per row:", [max(row) for row in A])

coords = {(row, col): A[row][col] for row in range(len(A)) for col in range(len(A[row]))}
print("coord count:", len(coords))
print("coord(1,2):", coords[(1, 2)])
nonzero = {(row, col): A[row][col] for row in range(len(A)) for col in range(len(A[row])) if A[row][col] % 2 == 1}
print("odd coords:", sorted(nonzero.items()))
print("odd coordinate count:", len(nonzero))

unique_values = {value for row in A for value in row}
print("unique count:", len(unique_values))
print("value 10 present:", 10 in unique_values)
print("value 5 present:", 5 in unique_values)

pairs = [(row_index, col_index) for row_index in range(2) for col_index in range(2) if row_index != col_index]
print("off diagonal pairs:", pairs)

product = identity(3)
for step in range(3):
    product = multiply(product, [[step + 1, 0, 0], [0, step + 1, 0], [0, 0, step + 1]])
print("diagonal product:", product)

trace = sum(A[row][row] for row in range(len(A)))
print("trace:", trace)
print("generator sum squares:", sum(value * value for value in flat))
print("matrix shape:", f"{len(A)}x{len(A[0])}")
