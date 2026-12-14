"""A binary search tree with recursive insert, traversal, deletion and checks.

Nodes use slots. Traversal is lazy through generators, deletion handles the two
child case with the in-order successor, and height/bounds are validated after
mutations.
"""


class Node:
    __slots__ = ("key", "left", "right")

    def __init__(self, key):
        self.key = key
        self.left = None
        self.right = None


class BinarySearchTree:
    def __init__(self):
        self.root = None
        self.size = 0

    def insert(self, key):
        self.root = self._insert(self.root, key)
        return self

    def _insert(self, node, key):
        if node is None:
            self.size += 1
            return Node(key)
        if key < node.key:
            node.left = self._insert(node.left, key)
        elif key > node.key:
            node.right = self._insert(node.right, key)
        return node

    def contains(self, key):
        node = self.root
        while node is not None:
            if key == node.key:
                return True
            if key < node.key:
                node = node.left
            else:
                node = node.right
        return False

    def walk(self):
        def visit(node):
            if node is None:
                return
            yield from visit(node.left)
            yield node.key
            yield from visit(node.right)

        return visit(self.root)

    def reverse_walk(self):
        def visit(node):
            if node is None:
                return
            yield from visit(node.right)
            yield node.key
            yield from visit(node.left)

        return visit(self.root)

    def height(self):
        def measure(node):
            if node is None:
                return 0
            left = measure(node.left)
            right = measure(node.right)
            return 1 + (left if left >= right else right)

        return measure(self.root)

    def delete(self, key):
        self.root, removed = self._delete(self.root, key)
        if removed:
            self.size -= 1
        return removed

    def _delete(self, node, key):
        if node is None:
            return None, False
        if key < node.key:
            node.left, removed = self._delete(node.left, key)
            return node, removed
        if key > node.key:
            node.right, removed = self._delete(node.right, key)
            return node, removed
        if node.left is None:
            return node.right, True
        if node.right is None:
            return node.left, True
        successor = node.right
        while successor.left is not None:
            successor = successor.left
        node.key = successor.key
        node.right, _ = self._delete(node.right, successor.key)
        return node, True

    def is_valid(self):
        values = list(self.walk())
        for index in range(1, len(values)):
            if values[index - 1] >= values[index]:
                return False
        return True


tree = BinarySearchTree()
keys = [50, 30, 70, 20, 40, 60, 80, 35, 45, 65]
for key in keys:
    tree.insert(key)

print("size:", tree.size)
print("height:", tree.height())
print("inorder:", list(tree.walk()))
print("reverse:", list(tree.reverse_walk()))
print("valid:", tree.is_valid())
print("contains 40:", tree.contains(40), "contains 41:", tree.contains(41))

first_three = []
for value in tree.walk():
    first_three.append(value)
    if len(first_three) == 3:
        break
print("lazy first three:", first_three)

for key in [20, 30, 50, 99]:
    removed = tree.delete(key)
    print("delete", key, "->", removed, "size", tree.size)
    print("  inorder:", list(tree.walk()), "valid:", tree.is_valid())

print("final height:", tree.height())
print("min:", list(tree.walk())[0], "max:", list(tree.walk())[-1])
print("root:", tree.root.key)
