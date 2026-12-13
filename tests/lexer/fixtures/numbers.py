"""Every numeric literal spelling the lexer must accept."""

integers = (
    0,
    7,
    1_000_000,
    0b1010,
    0B_1010,
    0o755,
    0O_755,
    0xFF,
    0X_FF,
    0xDEAD_BEEF,
    0b1_0_1,
    0o1_2_3,
    00,
    0_0,
)

floats = (
    0.0,
    1.0,
    1.,
    .5,
    1.5,
    1_000.000_1,
    1e10,
    1E+10,
    1e-10,
    1_0e1_0,
    1.5e3,
    .5e-2,
    1.e2,
)

imaginary = (
    1j,
    1J,
    2.5j,
    .5j,
    1e3j,
    1_0j,
)
