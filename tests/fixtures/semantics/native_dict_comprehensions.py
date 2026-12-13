"""Dictionary and set comprehensions for the native backend.

Set comprehension results are only inspected with len() and membership: their
iteration order is not portable, so they are never printed whole.
"""

squares = {n: n * n for n in range(5)}
print(squares)
print(len(squares))
print(squares[3])

evens = {n: n * 2 for n in range(6) if n % 2 == 0}
print(evens)
print(len(evens))

odds = {n: n * n for n in range(7) if n % 2 == 1}
print(odds)
print(len(odds))

grid = {i * 10 + j: i + j for i in range(2) for j in range(3)}
print(grid)
print(len(grid))
print(grid[12])

pairs = {i: [i, i + 1] for i in range(3)}
print(pairs)
print(pairs[2])

filtered_grid = {i * 10 + j: i * j for i in range(3) for j in range(3) if i != j}
print(filtered_grid)
print(len(filtered_grid))

residues = {n % 3 for n in range(10)}
print(len(residues))
print(0 in residues)
print(1 in residues)
print(2 in residues)
print(3 in residues)

large = {n for n in range(20) if n > 15}
print(len(large))
print(16 in large)
print(20 in large)

words = {word for word in ["ada", "alan", "ada"]}
print(len(words))
print("ada" in words)
print("alan" in words)
print("grace" in words)
