"""String literals: triple quotes, adjacent chunks, prefixes and escapes."""

message = """scute
runs native"""
print(message)
print(len(message))
print(repr(message))

joined = ("scute "
          "runs "
          "native")
print(joined)

print("a" 'b' """c""" '''d''')
print("" "left" "" "right" "")
print("line"  # a comment between chunks
      "continued")

print("""quote " and ' inside""")
print('''single ' and " inside''')
print("""escaped \""" delimiter""")
print("""ends with quote " """)

print(r"raw\n\t\x41")
print(r"raw \" quote")
print(u"unicode " U"prefix")
print("tab\tsep")
print(repr("line\nbreak"))
print(repr("carriage\rreturn"))
print("hex:\x41\x42\x43")
print("backslash:\\")
print("line \
continuation")
print(len("""a
b"""))
print(repr("adjacent " "literals"))
