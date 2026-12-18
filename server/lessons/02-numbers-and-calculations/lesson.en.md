# Calculate with numbers

## Goals
- Understand numeric values and arithmetic operators.
- Store numeric values and calculated results in variables.
- Predict calculation order and control it with parentheses.
- Print clearly labeled answers.

## Concepts
- Numbers
- Arithmetic
- Operator precedence
- Parentheses

## Learning Path
### Step 1 — Learn numbers and arithmetic operators
**Explanation:** An unquoted value such as `6` is a number, while `"6"` is text. The operators `+`, `-`, `*`, and `/` create numeric results for addition, subtraction, multiplication, and division; a variable can store either an original number or a calculated result.
**Task:** Discuss the examples `stars = 6` and `total = stars + 2`: identify the stored values and predict the result, then explain why `"6" + 2` would not be the same numeric calculation.
**Checkpoint:** The learner distinguishes a number from numeric-looking text and explains what each arithmetic operator does.
**Hint:** Quotation marks change digits into text; arithmetic in this lesson needs numeric values.

### Step 2 — Learn calculation order
**Explanation:** Multiplication and division happen before addition and subtraction. Parentheses explicitly group a part to calculate first, so `2 + 3 * 4` and `(2 + 3) * 4` produce different results.
**Task:** Predict both example results and explain which operation Python performs first in each expression.
**Checkpoint:** The learner correctly traces both expressions and explains how parentheses change the order.
**Hint:** Calculate the parenthesized part first; without parentheses, do multiplication or division before addition or subtraction.

### Step 3 — Apply numeric assignment
**Explanation:** Choosing two nonzero numeric values provides reusable inputs for several calculations and avoids division by zero.
**Task:** Create two variables and assign each an unquoted number, then inspect their types.
**Checkpoint:** Both variables exist with the number type, and the second value is nonzero.
**Hint:** Write one assignment per line and do not put quotation marks around the numbers.

### Step 4 — Apply the four arithmetic operations
**Explanation:** A calculation on the right side of `=` runs first, and its numeric result is then stored under the variable name on the left.
**Task:** Store the sum, difference, product, and quotient of the two original variables in four clearly named variables.
**Checkpoint:** All four result variables contain the values predicted by the learner.
**Hint:** Use the two original variable names with one arithmetic operator in each assignment.

### Step 5 — Apply grouping with parentheses
**Explanation:** A grouped expression demonstrates that the programmer can intentionally control calculation order rather than relying only on precedence.
**Task:** Create one new calculation using at least two different operators and parentheses, and predict its result before running.
**Checkpoint:** The actual value matches the learner's step-by-step prediction.
**Hint:** First choose the part that should happen earlier and place only that part in parentheses.

### Step 6 — Communicate the answers
**Explanation:** A bare number does not explain itself, so printed labels should identify what each calculated value represents.
**Task:** Print every calculated result with a short, accurate text label.
**Checkpoint:** The Console clearly identifies the sum, difference, product, quotient, and grouped result.
**Hint:** Pass a quoted label and its result variable to print, separated by a comma.

## Starter Code
```python
# Choose two numbers and calculate with them.
```

## Completion Criteria
- Explain numbers, the four arithmetic operators, precedence, and parentheses
- Store two numeric values
- Calculate addition, subtraction, multiplication, and division results
- Use parentheses in a calculation with multiple operators
- Print every result with a clear label

## Tutor Guidance
Teach number values, operators, and calculation order through Steps 1–2 before requesting lesson code. Let the learner reason through each example and operation, adjusting the depth to their age and demonstrated knowledge. During Steps 3–6, ask for predictions before execution and verify the real variables and Console output with read_code and run_code. If division by zero occurs, explain why the divisor is invalid and let the learner choose a different value rather than supplying the solution.
