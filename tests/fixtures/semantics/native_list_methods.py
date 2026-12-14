"""Built-in list methods called directly on list objects."""

numbers = [10, 20, 30]
numbers.append(40)
print(numbers)
numbers.append(50)
print(numbers)
print(len(numbers))

alias = numbers
alias.append(60)
print(numbers)
print(alias)
print(len(alias))

holder = {"items": [1, 2]}
holder["items"].append(3)
print(holder["items"])
print(holder)

rows = [[1], [2]]
rows[0].append(9)
rows[1].append(8)
print(rows)

extended = [1, 2]
extended.extend([3, 4])
print(extended)
extended.extend([])
print(extended)
extended.extend((5, 6))
print(extended)
extended.extend(["seven"])
print(extended)

letters = ["a"]
letters.extend(["b", "c"])
letters.extend(("d",))
print(letters)
print(len(letters))

inserts = [1, 2, 3]
inserts.insert(0, 0)
print(inserts)
inserts.insert(2, 99)
print(inserts)
inserts.insert(-1, 88)
print(inserts)
inserts.insert(-100, -1)
print(inserts)
inserts.insert(100, 101)
print(inserts)
inserts.insert(len(inserts), "end")
print(inserts)

popped = [1, 2, 3, 4]
print(popped.pop())
print(popped)
print(popped.pop(0))
print(popped)
print(popped.pop(-1))
print(popped)
popped.append(5)
popped.append(6)
print(popped)
print(popped.pop(1))
print(popped)

removed = ["a", "b", "c", "b"]
removed.remove("b")
print(removed)
removed.remove("b")
print(removed)
removed.remove("c")
print(removed)
print(len(removed))

items = [10, 20, 30, 20, 10]
print(items.index(10))
print(items.index(20))
print(items.index(30))
print(items.count(10))
print(items.count(20))
print(items.count(30))
print(items.count(99))

ordering = [3, 1, 2]
ordering.reverse()
print(ordering)
ordering.reverse()
print(ordering)
ordering.append(2)
print(ordering)
print(ordering.count(2))

empty_list = []
print(len(empty_list))
empty_list.append("one")
print(empty_list)
empty_list.clear()
print(empty_list)
print(len(empty_list))

cleared = [1, 2, 3]
cleared.clear()
print(cleared)

original = [1, 2, 3]
clone = original.copy()
clone.append(4)
print(original)
print(clone)
print(len(original))
print(len(clone))
original.append(5)
print(original)
print(clone)
clone.remove(1)
print(original)
print(clone)

nested = [[1, 2], [3]]
nested_copy = nested.copy()
nested_copy.append([4])
print(nested)
print(nested_copy)
print(len(nested))
print(len(nested_copy))

sortable = [5, 1, 4, 2, 3]
sort_result = sortable.sort()
print(sortable)
print(sort_result)
words = ["b", "a", "c", "aa"]
words.sort()
print(words)
nested_sort = [[2], [1, 5], [1]]
nested_sort.sort()
print(nested_sort)

