"""Classic algorithms over lists and integers.

Insertion sort, merge sort, binary search, a prime sieve, Euclid's algorithm,
recursive factorial (arbitrary precision) and the Collatz conjecture. Every
result is printed so the program is a deterministic differential check.
"""


def insertion_sort(values):
    result = []
    for value in values:
        position = len(result)
        while position > 0 and result[position - 1] > value:
            position -= 1
        result.insert(position, value)
    return result


def merge(left, right):
    merged = []
    i = 0
    j = 0
    while i < len(left) and j < len(right):
        if left[i] <= right[j]:
            merged.append(left[i])
            i += 1
        else:
            merged.append(right[j])
            j += 1
    while i < len(left):
        merged.append(left[i])
        i += 1
    while j < len(right):
        merged.append(right[j])
        j += 1
    return merged


def merge_sort(values):
    if len(values) <= 1:
        return values
    middle = len(values) // 2
    return merge(merge_sort(values[:middle]), merge_sort(values[middle:]))


def binary_search(values, target):
    low = 0
    high = len(values) - 1
    while low <= high:
        middle = (low + high) // 2
        if values[middle] == target:
            return middle
        if values[middle] < target:
            low = middle + 1
        else:
            high = middle - 1
    return -1


def sieve(limit):
    flags = [True] * (limit + 1)
    flags[0] = False
    flags[1] = False
    candidate = 2
    while candidate * candidate <= limit:
        if flags[candidate]:
            multiple = candidate * candidate
            while multiple <= limit:
                flags[multiple] = False
                multiple += candidate
        candidate += 1
    primes = []
    for number in range(limit + 1):
        if flags[number]:
            primes.append(number)
    return primes


def gcd(a, b):
    while b != 0:
        a, b = b, a % b
    return a


def factorial(n):
    if n <= 1:
        return 1
    return n * factorial(n - 1)


def collatz_steps(start):
    steps = 0
    value = start
    while value != 1:
        if value % 2 == 0:
            value = value // 2
        else:
            value = 3 * value + 1
        steps += 1
    return steps


unsorted = [7, 2, 9, 4, 2, 8, 1, 5]
print("input:", unsorted)
print("insertion:", insertion_sort(unsorted))
print("merge:", merge_sort(unsorted))

ordered = merge_sort(unsorted)
for target in [1, 2, 5, 9, 10]:
    print(f"find {target}:", binary_search(ordered, target))

primes = sieve(50)
print("primes:", primes)
print("prime count:", len(primes))
print("prime sum:", sum(primes))

print("gcd:", gcd(84, 30), gcd(17, 5), gcd(0, 9))
print("factorial:", factorial(10))
print("big factorial:", factorial(30))

lengths = []
longest = 0
longest_start = 1
for start in range(1, 1001):
    steps = collatz_steps(start)
    lengths.append(steps)
    if steps > longest:
        longest = steps
        longest_start = start

print("collatz max length:", longest, "at", longest_start)
print("collatz total steps:", sum(lengths))
