# Add and compare values

## Goals
- Plan a small data flow from values to a sum and a comparison.
- Understand how if/else selects exactly one of two branches.
- Print a clear result for either outcome.
- Predict and test both branches.

## Concepts
- Variables
- Addition
- Comparison
- if/else

## Learning Path
### Step 1 — Learn the calculation and decision flow
**Explanation:** A program can transform data in stages: store starting values, calculate a result, compare that result, and use the Boolean answer to choose an action. Giving each intermediate value a clear variable name makes this flow visible.
**Task:** Trace the distinct example `left = 2`, `right = 3`, `total = left + right`, `total > 4`, explaining what value exists after each line.
**Checkpoint:** The learner explains how the original values produce a stored sum and then a Boolean comparison result.
**Hint:** Follow the values in execution order rather than trying to reason about every line at once.

### Step 2 — Learn how if and else divide outcomes
**Explanation:** An if/else decision has two mutually exclusive branches. Python tests the if condition first, runs its indented block when True, otherwise runs the aligned `else:` block, and never runs both branches in one pass.
**Task:** Predict which branch the example sum would select for two different comparison limits and explain why `else` needs no additional condition.
**Checkpoint:** The learner explains that else means “all remaining cases” and that exactly one branch runs.
**Hint:** Once the if question is answered False, only the alternative remains.

### Step 3 — Learn the shared block structure
**Explanation:** Both `if` and `else` headers end with colons and align at the same indentation level. Each branch action is indented four spaces beneath its own header, so indentation shows which message belongs to which outcome.
**Task:** Describe the correct starting columns for an if header, its message, an else header, and its message.
**Checkpoint:** The learner can explain the alignment and indentation of the complete two-branch structure.
**Hint:** Headers align with each other; branch bodies align with each other four spaces farther right.

### Step 4 — Apply values and addition
**Explanation:** Three learner-chosen numeric values provide two addends and one separate value against which to compare their sum.
**Task:** Define three numeric variables, add the first two, and store the result in a clearly named sum variable.
**Checkpoint:** All starting variables are numbers and the sum variable contains the predicted result.
**Hint:** Use one assignment per starting value and both first variable names on the right of the sum assignment.

### Step 5 — Apply the two-branch decision
**Explanation:** Comparing the stored sum with the third value creates the condition, and distinct branch messages make either outcome understandable.
**Task:** Write an if/else decision testing whether the sum is greater than the third value, with one accurate printed message in each branch.
**Checkpoint:** The structure is valid and exactly one message accurately describes the chosen values.
**Hint:** Align else with if, end both headers with colons, and indent each message four spaces.

### Step 6 — Verify both branches
**Explanation:** Testing values on both sides of the comparison demonstrates that the program chooses rather than merely printing one fixed result.
**Task:** Predict and run values that select the if branch, then change the third value and predict and run values that select the else branch.
**Checkpoint:** Both messages are observed in separate runs and each correctly describes its comparison.
**Hint:** Keep the calculation and branch structure fixed so only the comparison outcome changes.

## Starter Code
```python
# Add two values, then compare the sum with a third.
```

## Completion Criteria
- Explain the value-to-sum-to-comparison flow and how if/else selects one branch
- Define three numeric values and compute the sum of the first two
- Compare the sum with the third value using if/else
- Print a distinct and accurate message in each branch
- Predict and demonstrate both branches in separate runs

## Tutor Guidance
Teach Steps 1–3 with a distinct traceable example and discussion before requesting the lesson implementation. Confirm that the learner understands the alternative role of else and the shared indentation structure. During Steps 4–6, let the learner choose all values and messages, and verify each checkpoint and both branch runs with read_code, run_code, Variables, and Console output. If the wrong branch runs, trace the calculated sum and comparison before discussing the branch code.
