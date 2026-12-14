"""A least-recently-used cache implemented with a dict's insertion order.

The cache stores at most `capacity` entries and refreshes recency by deleting
and re-inserting a key. A second, recursive function uses the cache as a
memoisation table.
"""


class LRUCache:
    def __init__(self, capacity):
        self.capacity = capacity
        self.store = {}
        self.hits = 0
        self.misses = 0
        self.evictions = 0

    def get(self, key):
        if key not in self.store:
            self.misses += 1
            return None
        value = self.store[key]
        del self.store[key]
        self.store[key] = value
        self.hits += 1
        return value

    def put(self, key, value):
        if key in self.store:
            del self.store[key]
        elif len(self.store) >= self.capacity:
            oldest = None
            for existing in self.store:
                oldest = existing
                break
            del self.store[oldest]
            self.evictions += 1
        self.store[key] = value

    def keys(self):
        return list(self.store)

    def __len__(self):
        return len(self.store)


cache = LRUCache(3)
cache.put("a", 1)
cache.put("b", 2)
cache.put("c", 3)
print("keys:", cache.keys())
print("get b:", cache.get("b"))
cache.put("d", 4)
print("keys after d:", cache.keys())
print("get a:", cache.get("a"))
print("keys:", cache.keys())
cache.put("e", 5)
print("keys after e:", cache.keys())
print("stats:", cache.hits, cache.misses, cache.evictions, len(cache))

requests = ["b", "d", "e", "b", "z", "d", "d"]
for key in requests:
    value = cache.get(key)
    print(f"request {key}:", value)


class Fib:
    def __init__(self):
        self.memo = {0: 0, 1: 1}
        self.calls = 0

    def compute(self, n):
        if n in self.memo:
            return self.memo[n]
        self.calls += 1
        value = self.compute(n - 1) + self.compute(n - 2)
        self.memo[n] = value
        return value


fib = Fib()
print("fib(10):", fib.compute(10))
print("fib(40):", fib.compute(40))
print("memo size:", len(fib.memo))
print("recursive calls:", fib.calls)

values = []
for n in range(0, 15):
    values.append(fib.compute(n))
print("first 15:", values)
