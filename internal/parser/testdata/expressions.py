x = a + b * c ** -d // e % f @ g << h >> i & j ^ k | bit
y = a < b <= c == d != e > f >= g is h is not i in j not in k
z = a and b and c or d or not e
w = a if b else c if d else e
n = lambda x, y=1, *args, z, **kw: x + y
call = f(1, x, *args, key=value, **kwargs)
generator = g(x for x in xs)
filtered = (y for y in ys if y)

list_value = [1, *xs, 3]
set_value = {1, *xs, 3}
dict_value = {"a": 1, **mapping}
empty_dict = {}
empty_list = []
empty_tuple = ()
one_tuple = (1,)
nested = (a, (b, c))

item = a[1]
part = a[1:2]
stepped = a[:2:3]
full_slice = a[::]
multi = a[1, 2]
starred = a[*xs]
trailing = a[1,]

list_comp = [x * 2 for x in xs if x > 0]
set_comp = {x for x in xs}
dict_comp = {k: v for k, v in items if k}
async_comp = [x async for x in xs]

if (count := len(xs)) > 0:
    print(count)
while (line := read()):
    print(line)
paren_walrus = (n := 10)
