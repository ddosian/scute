"""Lists, tuples, dicts, sets, slicing, comprehensions and core builtins."""

numbers = [5, 3, 8, 1, 9, 2, 7, 4, 6]
print(numbers)
print(numbers[2:6])
print(numbers[::2])
print(numbers[::-1])

print(sorted(numbers))
print(sum(numbers), min(numbers), max(numbers))

squares_of_odds = [n * n for n in numbers if n % 2 == 1]
print(squares_of_odds)

names = ["ann", "bob", "carol"]
lengths = {name: len(name) for name in names}
print(lengths["carol"])

languages = {"python", "rust", "go"}
compiled = {"rust", "go", "c"}
print(sorted(languages | compiled))
print(sorted(languages & compiled))
print(sorted(languages - compiled))
print("python" in languages)

point = (3, 4)
x, y = point
print(x, y)

pairs = {"one": 1, "two": 2}
pairs.update({"three": 3})
print(pairs["one"], pairs["two"], pairs["three"])
print(pairs | {"four": 4})

for index, name in enumerate(names):
    print(index, name)

for name, length in zip(names, [3, 3, 5]):
    print(name, length)

for key in sorted(pairs):
    print(key, pairs[key])
