squares = [value * value for value in values if value]
unique = {value for value in values}
mapping = {key: value for key, value in items}
stream = (value for value in values)
nested = [[inner for inner in row] for row in rows]
captured = [(total := value) for value in values]
