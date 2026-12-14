"""Cooperative multiple inheritance and C3 MRO in a request pipeline.

Every layer contributes a step and delegates through zero-argument super(), so
the diamond shares the root exactly once and the printed order follows the MRO.
"""


class AccessDenied(Exception):
    pass


class Handler:
    def __init__(self, name):
        self.name = name
        self.events = []

    def handle(self, request):
        self.events.append("handler:" + request)
        return ["handler(" + request + ")"]


class LoggingMixin(Handler):
    def __init__(self, name, log_prefix="log"):
        super().__init__(name)
        self.log_prefix = log_prefix

    def handle(self, request):
        self.events.append(self.log_prefix + ":start:" + request)
        result = super().handle(request)
        self.events.append(self.log_prefix + ":end:" + request)
        return ["log"] + result


class AuthMixin(Handler):
    def handle(self, request):
        if request == "secret":
            raise AccessDenied("denied")
        self.events.append("auth:" + request)
        return ["auth"] + super().handle(request)


class TimingMixin(Handler):
    def handle(self, request):
        self.events.append("timer")
        result = super().handle(request)
        return result + ["timer"]


class TrimMixin(Handler):
    def handle(self, request):
        cleaned = request.strip().lower()
        self.events.append("trim:" + cleaned)
        return ["trim"] + super().handle(cleaned)


class ApiRequest(LoggingMixin, AuthMixin, TimingMixin, TrimMixin, Handler):
    pass


class StrictRequest(AuthMixin, LoggingMixin, Handler):
    def handle(self, request):
        self.events.append("strict")
        return ["strict"] + super().handle(request)


print("ApiRequest MRO:", [cls.__name__ for cls in ApiRequest.__mro__])
print("StrictRequest MRO:", [cls.__name__ for cls in StrictRequest.__mro__])

api = ApiRequest("api")
result = api.handle("  Hello  ")
print("result:", result)
print("events:", api.events)
print("isinstance:", isinstance(api, LoggingMixin), isinstance(api, Handler))
print("issubclass:", issubclass(ApiRequest, AuthMixin), issubclass(ApiRequest, str))

strict = StrictRequest("strict")
print("strict result:", strict.handle("  Data  "))
print("strict events:", strict.events)

try:
    api.handle("secret")
except AccessDenied as error:
    print("denied:", error)
print("events after denial:", api.events[-3:])

# Method resolution is dynamic after monkey patching an intermediate class.
original = TimingMixin.handle


def marked(self, request):
    return original(self, request) + ["marked"]


TimingMixin.handle = marked
patched = ApiRequest("patched")
print("patched result:", patched.handle("value"))
TimingMixin.handle = original

print("root count in MRO:", [cls.__name__ for cls in ApiRequest.__mro__].count("Handler"))
print("second mro root:", [cls.__name__ for cls in StrictRequest.__mro__][-1])
