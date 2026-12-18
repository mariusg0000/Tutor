# Choose between several outcomes

## Goals
- Understand how if/elif/else tests several choices in order.
- Design complete, non-overlapping categories.
- Reason about condition order and boundary values.
- Build and test every branch.

## Concepts
- elif
- Multiple branches
- Condition order
- Boundaries

## Learning Path
### Step 1 — Learn how several branches are chosen
**Explanation:** An if/elif/else chain tests conditions from top to bottom. Python runs the first branch whose condition is True, skips every later branch, and uses else only when all earlier conditions are False, so one run produces exactly one outcome.
**Task:** Explain the path through a three-branch everyday example and what happens after the first matching condition.
**Checkpoint:** The learner explains ordered testing, first-match behavior, and the final fallback.
**Hint:** Trace each question in order and stop as soon as one answer is True.

### Step 2 — Learn categories and condition order
**Explanation:** Categories must cover the intended values without accidental gaps, and order matters when conditions could both match. For example, checking `score >= 90` before `score >= 70` preserves both categories; reversing them would make the higher category unreachable.
**Task:** Predict the result for a score of 95 in both condition orders and explain why one order hides a branch.
**Checkpoint:** The learner identifies the reachable and unreachable ordering and explains the first-match cause.
**Hint:** Ask which condition becomes True first, not merely which conditions are mathematically True.

### Step 3 — Learn boundary notation
**Explanation:** A boundary is the exact value where neighboring categories meet. Operators `<`, `<=`, `>`, and `>=` decide which category owns that value, so testing the boundary and the values immediately beside it reveals gaps or overlaps.
**Task:** Compare `temperature < 10` with `temperature <= 10` and explain where the exact value 10 belongs in each design.
**Checkpoint:** The learner explains how including `=` changes ownership of the boundary value.
**Hint:** Substitute the exact boundary into the comparison and answer the resulting yes-or-no question.

### Step 4 — Apply category planning
**Explanation:** Planning the input, three outcome labels, and their boundaries before coding makes the decision structure easier to order and verify.
**Task:** Choose a numeric subject such as a score or temperature and describe three complete categories, including which category owns each boundary.
**Checkpoint:** Every intended value belongs to one clearly described category and the learner can state the planned condition order.
**Hint:** Write the categories from high to low or low to high and mark whether each boundary is included.

### Step 5 — Apply if/elif/else
**Explanation:** The planned order becomes one aligned if header, at least one aligned elif header, and one aligned else header, each with its own four-space-indented result.
**Task:** Create the numeric value and implement the three categories so each branch prints a distinct, accurate message.
**Checkpoint:** The program has a valid complete chain and prints exactly one intended category for a representative value.
**Hint:** Align all branch headers, end each with a colon, and indent each corresponding message equally.

### Step 6 — Verify branches and boundaries
**Explanation:** Representative values show that each branch is reachable, while exact boundary values and nearby values verify the comparison operators and ordering.
**Task:** Record predictions, then run one value from every category and values at and beside every boundary; correct and retest any mismatch.
**Checkpoint:** Every branch is reached, every boundary belongs to the intended category, and each run prints one message.
**Hint:** Change only the tested value between runs and trace conditions from top to bottom when a prediction fails.

## Starter Code
```python
# Classify one value into three categories.
```

## Completion Criteria
- Explain ordered first-match behavior, elif, else, and boundary operators
- Define three clear, complete, and reachable categories
- Use one if, at least one elif, and one else branch
- Print exactly one accurate category message per run
- Predict and test every branch and all category boundaries

## Tutor Guidance
Teach Steps 1–3 with branch tracing and contrasting condition orders before allowing implementation. Make the learner reason about exact boundaries rather than memorizing operators. In Steps 4–6, approve a coherent category plan before code, then verify condition order, every branch, and all boundary tests with read_code and run_code. If a category is unreachable or incorrect, walk through the existing checks in execution order and let the learner choose the correction.
