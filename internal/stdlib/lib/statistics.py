# statistics -- pinned pure-Python subset for Scute (P11.03).
#
# Supported: StatisticsError, mean, fmean, median, median_low, median_high,
# mode, multimode, pvariance, variance, pstdev, stdev.
#
# The numeric core uses exact integer ratios for int, bool and float inputs,
# matching CPython 3.12's _exact_ratio/_sum/_ss strategy.  Square roots for
# stdev/pstdev use the same round-to-odd integer square-root method as CPython
# and rely on exact big-integer true division for the final float rounding.
#
# Divergences from CPython 3.12:
#
# * Non-finite floats are handled with IEEE results for mean, variance,
#   pvariance, stdev and pstdev (NaN or infinities).  CPython 3.12's stdev and
#   pstdev happen to raise AttributeError on infinite input; this subset
#   returns the mathematically corresponding infinity/NaN instead.
# * Decimal, Fraction and custom real types are not supported; they raise the
#   documented TypeError from the numeric conversion.
# * normal distribution helpers, quantiles, geometric/harmonic means,
#   covariance/correlation, linear_regression, median_grouped and the
#   weights= form of fmean are absent.
#
# Unsupported names are absent from the module, so importing them is an
# explicit "cannot import name" diagnostic and attribute access is an
# AttributeError.  There is no host-stdlib fallback.

import math

__all__ = [
    "StatisticsError",
    "mean",
    "fmean",
    "median",
    "median_low",
    "median_high",
    "mode",
    "multimode",
    "pvariance",
    "variance",
    "pstdev",
    "stdev",
]


class StatisticsError(ValueError):
    pass


def _gcd(a, b):
    if a < 0:
        a = -a
    if b < 0:
        b = -b
    while b != 0:
        remainder = a % b
        a = b
        b = remainder
    return a


def _reduce(numerator, denominator):
    if denominator < 0:
        numerator = -numerator
        denominator = -denominator
    if numerator == 0:
        return 0, 1
    divisor = _gcd(numerator, denominator)
    return numerator // divisor, denominator // divisor


def _add(left, right):
    return _reduce(left[0] * right[1] + right[0] * left[1], left[1] * right[1])


def _sub(left, right):
    return _reduce(left[0] * right[1] - right[0] * left[1], left[1] * right[1])


def _mul(left, right):
    return _reduce(left[0] * right[0], left[1] * right[1])


def _div(left, right):
    if right[0] == 0:
        raise ZeroDivisionError("division by zero")
    return _reduce(left[0] * right[1], left[1] * right[0])


def _scale(value, factor):
    return _reduce(value[0] * factor, value[1])


def _float_ratio(value):
    if value == 0.0:
        return 0, 1
    negative = value < 0.0
    work = value
    if negative:
        work = -work
    steps = 0
    while work >= 2.0:
        work = work / 2.0
        steps += 1
    while work < 1.0:
        work = work * 2.0
        steps -= 1
    fractional = 0
    while work != math.floor(work):
        work = work * 2.0
        fractional += 1
    numerator = math.floor(work)
    if negative:
        numerator = -numerator
    exponent = steps - fractional
    if exponent >= 0:
        numerator = numerator << exponent
        denominator = 1
    else:
        denominator = 1 << (-exponent)
    return _reduce(numerator, denominator)


def _collect(data):
    ratios = []
    all_int = True
    has_nan = False
    has_pos_inf = False
    has_neg_inf = False
    for value in data:
        if isinstance(value, bool):
            if value:
                ratios.append((1, 1))
            else:
                ratios.append((0, 1))
        elif isinstance(value, int):
            ratios.append((value, 1))
        elif isinstance(value, float):
            all_int = False
            if math.isnan(value):
                has_nan = True
                ratios.append(None)
            elif math.isinf(value):
                if value > 0.0:
                    has_pos_inf = True
                else:
                    has_neg_inf = True
                ratios.append(None)
            else:
                ratios.append(_float_ratio(value))
        else:
            raise TypeError("can't convert type '" + type(value).__name__ + "' to numerator/denominator")
    return ratios, all_int, has_nan, has_pos_inf, has_neg_inf


def _sum_ratios(ratios):
    total = (0, 1)
    for ratio in ratios:
        total = _add(total, ratio)
    return total


def _sum_squares(ratios):
    total = (0, 1)
    for ratio in ratios:
        total = _add(total, _mul(ratio, ratio))
    return total


def _special_value(has_nan, has_pos_inf, has_neg_inf):
    if has_nan or (has_pos_inf and has_neg_inf):
        return math.nan
    if has_pos_inf:
        return math.inf
    if has_neg_inf:
        return -math.inf
    return 0.0


def _convert(value, as_int):
    if as_int and value[1] == 1:
        return value[0]
    return value[0] / value[1]


def mean(data):
    ratios, all_int, has_nan, has_pos_inf, has_neg_inf = _collect(data)
    count = len(ratios)
    if count < 1:
        raise StatisticsError("mean requires at least one data point")
    if has_nan or has_pos_inf or has_neg_inf:
        return _special_value(has_nan, has_pos_inf, has_neg_inf) / count
    total = _sum_ratios(ratios)
    value = _div(total, (count, 1))
    return _convert(value, all_int)


def fmean(data, weights=None):
    if weights is not None:
        raise TypeError("fmean() weights= is not supported by the pinned statistics subset")
    ratios, all_int, has_nan, has_pos_inf, has_neg_inf = _collect(data)
    count = len(ratios)
    if count < 1:
        raise StatisticsError("fmean requires at least one data point")
    if has_nan or has_pos_inf or has_neg_inf:
        return _special_value(has_nan, has_pos_inf, has_neg_inf) / count
    total = _sum_ratios(ratios)
    exact_sum = total[0] / total[1]
    return exact_sum / count


def median(data):
    ordered = sorted(data)
    count = len(ordered)
    if count == 0:
        raise StatisticsError("no median for empty data")
    if count % 2 == 1:
        return ordered[count // 2]
    index = count // 2
    return (ordered[index - 1] + ordered[index]) / 2


def median_low(data):
    ordered = sorted(data)
    count = len(ordered)
    if count == 0:
        raise StatisticsError("no median for empty data")
    if count % 2 == 1:
        return ordered[count // 2]
    return ordered[count // 2 - 1]


def median_high(data):
    ordered = sorted(data)
    count = len(ordered)
    if count == 0:
        raise StatisticsError("no median for empty data")
    return ordered[count // 2]


def mode(data):
    counts = {}
    order = []
    for value in data:
        if value in counts:
            counts[value] = counts[value] + 1
        else:
            counts[value] = 1
            order.append(value)
    if len(order) == 0:
        raise StatisticsError("no mode for empty data")
    best = order[0]
    best_count = counts[best]
    for value in order:
        current = counts[value]
        if current > best_count:
            best = value
            best_count = current
    return best


def multimode(data):
    counts = {}
    order = []
    for value in data:
        if value in counts:
            counts[value] = counts[value] + 1
        else:
            counts[value] = 1
            order.append(value)
    if len(order) == 0:
        return []
    maximum = counts[order[0]]
    for value in order:
        if counts[value] > maximum:
            maximum = counts[value]
    result = []
    for value in order:
        if counts[value] == maximum:
            result.append(value)
    return result


def _deviation_sum(data, center):
    if center is not None:
        squares = []
        for value in data:
            difference = value - center
            squares.append(difference * difference)
        ratios, all_int, has_nan, has_pos_inf, has_neg_inf = _collect(squares)
        count = len(ratios)
        if has_nan or has_pos_inf or has_neg_inf:
            special = _special_value(has_nan, has_pos_inf, has_neg_inf)
            if math.isnan(special):
                return None, count, all_int, math.nan
            return None, count, all_int, math.inf
        return _sum_ratios(ratios), count, all_int, None
    ratios, all_int, has_nan, has_pos_inf, has_neg_inf = _collect(data)
    count = len(ratios)
    if has_nan or has_pos_inf or has_neg_inf:
        special = _special_value(has_nan, has_pos_inf, has_neg_inf)
        if math.isnan(special):
            return None, count, all_int, math.nan
        return None, count, all_int, math.inf
    if count == 0:
        return (0, 1), 0, all_int, None
    total = _sum_ratios(ratios)
    total_squares = _sum_squares(ratios)
    numerator = _sub(_scale(total_squares, count), _mul(total, total))
    return _div(numerator, (count, 1)), count, all_int, None


def pvariance(data, mu=None):
    ss, count, all_int, special = _deviation_sum(data, mu)
    if count < 1:
        raise StatisticsError("pvariance requires at least one data point")
    if special is not None:
        if math.isnan(special):
            return math.nan
        return math.inf
    value = _div(ss, (count, 1))
    return _convert(value, all_int)


def variance(data, xbar=None):
    ss, count, all_int, special = _deviation_sum(data, xbar)
    if count < 2:
        raise StatisticsError("variance requires at least two data points")
    if special is not None:
        if math.isnan(special):
            return math.nan
        return math.inf
    value = _div(ss, (count - 1, 1))
    return _convert(value, all_int)


def _bit_length(value):
    if value < 0:
        value = -value
    bits = 0
    while value > 0:
        bits += 1
        value = value >> 1
    return bits


def _isqrt(value):
    if value <= 0:
        return 0
    estimate = 1 << ((_bit_length(value) + 1) // 2)
    while True:
        next_estimate = (estimate + value // estimate) // 2
        if next_estimate >= estimate:
            return estimate
        estimate = next_estimate


def _isqrt_rto(numerator, denominator):
    root = _isqrt(numerator // denominator)
    if root * root * denominator != numerator:
        if root % 2 == 0:
            root += 1
    return root


def _float_sqrt_of_frac(numerator, denominator):
    if numerator == 0:
        return 0.0
    if numerator < 0:
        raise ValueError("math domain error")
    width = 109
    shift = (_bit_length(numerator) - _bit_length(denominator) - width) // 2
    if shift >= 0:
        scaled = _isqrt_rto(numerator, denominator << (2 * shift))
        top = scaled << shift
        bottom = 1
    else:
        top = _isqrt_rto(numerator << (-2 * shift), denominator)
        bottom = 1 << (-shift)
    return top / bottom


def stdev(data, xbar=None):
    ss, count, all_int, special = _deviation_sum(data, xbar)
    if count < 2:
        raise StatisticsError("stdev requires at least two data points")
    if special is not None:
        return math.sqrt(special)
    value = _div(ss, (count - 1, 1))
    return _float_sqrt_of_frac(value[0], value[1])


def pstdev(data, mu=None):
    ss, count, all_int, special = _deviation_sum(data, mu)
    if count < 1:
        raise StatisticsError("pstdev requires at least one data point")
    if special is not None:
        return math.sqrt(special)
    value = _div(ss, (count, 1))
    return _float_sqrt_of_frac(value[0], value[1])
