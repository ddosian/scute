"""`with`, `try`/`except`/`finally` and cleanup ordering."""


class Section:
    def __init__(self, title):
        self.title = title

    def __enter__(self):
        print(f"enter {self.title}")
        return self.title

    def __exit__(self, exc_type, exc_value, traceback):
        print(f"exit {self.title}")
        return False


class IgnoreErrors:
    def __enter__(self):
        print("enter suppression")
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        print("exit suppression")
        return exc_type is not None


with Section("first") as name:
    print(f"inside {name}")

try:
    with Section("second"):
        print("about to fail")
        raise ValueError("boom")
except ValueError as error:
    print(f"caught {error}")
finally:
    print("finally")

with IgnoreErrors():
    raise RuntimeError("suppressed")

print("still running")
