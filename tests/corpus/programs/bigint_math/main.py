"""Exact arbitrary-precision arithmetic: modular power, gcd, factorials and Fibonacci.

All calculations are deterministic integer arithmetic. The program includes a
small textbook RSA round-trip and large exact values whose digits are printed
in full.
"""


def gcd(a, b):
    while b != 0:
        a, b = b, a % b
    return a


def extended_gcd(a, b):
    old_r = a
    r = b
    old_s = 1
    s = 0
    old_t = 0
    t = 1
    while r != 0:
        quotient = old_r // r
        old_r, r = r, old_r - quotient * r
        old_s, s = s, old_s - quotient * s
        old_t, t = t, old_t - quotient * t
    return old_r, old_s, old_t


def mod_inverse(value, modulus):
    divisor, coefficient, _ = extended_gcd(value, modulus)
    if divisor != 1:
        raise ValueError("not invertible")
    return coefficient % modulus


def mod_pow(base, exponent, modulus):
    result = 1 % modulus
    base = base % modulus
    while exponent > 0:
        if exponent % 2 == 1:
            result = (result * base) % modulus
        base = (base * base) % modulus
        exponent //= 2
    return result


def factorial(n):
    result = 1
    for value in range(2, n + 1):
        result *= value
    return result


def binomial(n, k):
    if k < 0 or k > n:
        return 0
    return factorial(n) // (factorial(k) * factorial(n - k))


def fibonacci(n):
    a = 0
    b = 1
    for _ in range(n):
        a, b = b, a + b
    return a


print("gcd:", gcd(1071, 462), gcd(2 ** 80, 3 ** 40))
g, x, y = extended_gcd(240, 46)
print("extended gcd:", g, x, y, "check:", 240 * x + 46 * y)
print("inverse:", mod_inverse(17, 3120))

p = 61
q = 53
n = p * q
phi = (p - 1) * (q - 1)
e = 17
d = mod_inverse(e, phi)
message = 65
cipher = mod_pow(message, e, n)
plain = mod_pow(cipher, d, n)
print("rsa:", n, e, d, cipher, plain, plain == message)

print("mod_pow big:", mod_pow(3, 200, 10 ** 30 + 7))
print("mod_pow equality:", mod_pow(3, 200, 10 ** 30 + 7) == (3 ** 200) % (10 ** 30 + 7))
print("fermat check:", mod_pow(2, 10 ** 9 + 6, 10 ** 9 + 7))

print("factorial 20:", factorial(20))
print("factorial 50:", factorial(50))
print("binomial 30,15:", binomial(30, 15))
print("binomial 100,50:", binomial(100, 50))
print("binomial 100,50 digits:", len(str(binomial(100, 50))))

print("fibonacci 10:", fibonacci(10))
print("fibonacci 100:", fibonacci(100))
print("fibonacci 300:", fibonacci(300))

print("power:", 2 ** 128)
print("power minus one:", 2 ** 128 - 1)
print("quotient:", (2 ** 128 - 1) // 641)
print("remainder:", (2 ** 128 - 1) % 641)
print("shift combine:", ((2 ** 100) << 20) >> 20 == 2 ** 100)

try:
    mod_inverse(4, 8)
except ValueError as error:
    print("inverse error:", error)
