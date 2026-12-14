"""FizzBuzz with `range`, `%` and f-strings.

Run with CPython 3.12 to see the reference output:

    python3 examples/fizzbuzz.py
"""

for number in range(1, 31):
    if number % 15 == 0:
        print("FizzBuzz")
    elif number % 3 == 0:
        print("Fizz")
    elif number % 5 == 0:
        print("Buzz")
    else:
        print(number)
