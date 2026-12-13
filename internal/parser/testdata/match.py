match value:
    case 1 | 2 | 3:
        small = True
    case -1:
        negative = True
    case "text" "joined":
        string = True
    case None:
        nothing = True
    case True:
        yes = True
    case [first, *rest]:
        sequence = True
    case (a, b):
        pair = True
    case {"key": captured, **remaining}:
        mapping = True
    case Point(x=0, y=0):
        origin = True
    case path.to.Value:
        qualified = True
    case str() as text if text:
        text_value = True
    case _:
        wildcard = True
