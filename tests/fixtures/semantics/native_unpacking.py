"""Exact and starred sequence unpacking."""

a, b, c = [1, 2, 3]
print(a, b, c)

x, y = (10, 20)
print(x, y)

p, q, r = range(3)
print(p, q, r)

s1, s2, s3 = "abc"
print(s1, s2, s3)

left = 1
right = 2
left, right = right, left
print(left, right)

first, second = [100, 200]
print(first, second)
first, second = second, first
print(first, second)

head, *middle, tail = [1, 2, 3, 4, 5]
print(head)
print(middle)
print(tail)

*start, last = (10, 20, 30)
print(start)
print(last)

first, *rest = "wxyz"
print(first)
print(rest)

one, *empty, two = [1, 2]
print(one)
print(empty)
print(two)

only, *nothing = [7]
print(only)
print(nothing)

(alpha, beta), gamma = (1, 2), 3
print(alpha, beta, gamma)

[p, [q, r]] = [4, [5, 6]]
print(p, q, r)

pairs = ((1, "one"), (2, "two"), (3, "three"))
for number, word in pairs:
    print(number, word)

rows = [[10, 11], [20, 21]]
for first_value, second_value in rows:
    print(first_value + second_value)

for first_item, *other_items in [[1, 2, 3], [4, 5], [6]]:
    print(first_item, other_items)

for whole in [(9, 8), (7, 6)]:
    print(whole)
