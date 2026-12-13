"""List creation, indexing, mutation and operators for the native backend."""

numbers = [10, 20, 30, 40]
print(numbers)
print([1, 2, 3])
print([])

print(numbers[0])
print(numbers[3])
print(numbers[-1])
print(numbers[-4])

numbers[1] = 25
print(numbers)
numbers[-1] = 45
print(numbers)

print(len(numbers))
print(len([]))

print(20 in [10, 20, 30])
print(99 in [10, 20, 30])
print(99 not in [10, 20, 30])
print(10 not in [10, 20, 30])

left = [1, 2]
right = [3, 4]
print(left + right)
print(left + [])
print([0] + left + right + [5])

print([1, 2] * 3)
print(3 * [7])
print([1, 2] * 0)
print([] * 5)

if []:
    print("empty is truthy")
else:
    print("empty is falsy")

if [0]:
    print("non-empty is truthy")
else:
    print("non-empty is falsy")

if [0, 0, 0]:
    print("three zeros are truthy")
