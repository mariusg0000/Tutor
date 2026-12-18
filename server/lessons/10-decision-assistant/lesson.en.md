# Build a decision assistant

## Goals
- Plan an interactive program before implementation.
- Connect input, conversion, variables, optional calculation, and decisions as one data flow.
- Build a complete if/elif/else assistant.
- Design and perform meaningful branch and boundary tests.

## Concepts
- Program planning
- Input and variables
- Comparisons
- if/elif/else
- Testing

## Learning Path
### Step 1 — Learn how to turn an idea into a program plan
**Explanation:** A small program plan identifies the user's input, its type, any calculation, the decision rules, and the output for each outcome. Planning these parts first prevents code from becoming a collection of disconnected statements.
**Task:** Analyze a distinct example such as a plant-watering assistant: identify what it would ask, what numeric value it would store, and what three outcomes it might produce, without writing its code.
**Checkpoint:** The learner can separate input, stored data, rules, and outputs in the example plan.
**Hint:** Describe what information enters the program, how it is interpreted, and what information leaves it.

### Step 2 — Learn the assistant's data flow
**Explanation:** An interactive numeric decision usually flows through `input` returning text, `int` or `float` converting it, a variable storing it, an optional calculation producing a comparison value, and an ordered decision selecting one output.
**Task:** Explain this flow in order and decide when int, float, or an extra calculated variable would be appropriate.
**Checkpoint:** The learner traces every transformation from the submitted characters to the final branch message.
**Hint:** At each stage, name both the current value and what the next operation changes about it.

### Step 3 — Learn how to design tests before code
**Explanation:** A test case pairs an input with a predicted outcome. One normal value for each branch proves reachability, while values at and beside each boundary reveal incorrect operators or condition order.
**Task:** Create a small test table for the example assistant with representative and boundary inputs and explain what defect each kind of test could reveal.
**Checkpoint:** The learner distinguishes branch tests from boundary tests and predicts one outcome for every planned case.
**Hint:** Include the exact boundary, one value just below it, and one just above it.

### Step 4 — Apply planning to a new assistant
**Explanation:** The learner's own assistant should have one clear purpose, one numeric answer, and at least three age-appropriate recommendations governed by unambiguous rules.
**Task:** Choose the assistant's purpose and state its prompt, numeric type, optional calculation, at least three outcomes, boundaries, and condition order before coding.
**Checkpoint:** The complete plan maps every intended input to one outcome and uses only supported language features.
**Hint:** A temperature, duration, quantity, or score often provides simple numeric boundaries without copying the earlier example.

### Step 5 — Apply input and preparation
**Explanation:** Implementing the data path before the decision makes the submitted and calculated values visible and independently verifiable.
**Task:** Add a clear introduction, read and convert the planned numeric input, and create any calculated or clearly named comparison value required by the plan.
**Checkpoint:** Valid input appears as a number in Variables and the value used by the decision matches the plan.
**Hint:** Keep input conversion and optional calculation on clear statements before the branch chain.

### Step 6 — Apply the complete decision
**Explanation:** The planned ordered rules become an if/elif/else chain whose branches each communicate one useful recommendation.
**Task:** Implement at least three outcomes with clear messages, readable names, and one useful comment.
**Checkpoint:** The program contains a complete valid decision and prints exactly one recommendation for a valid run.
**Hint:** Translate one planned rule at a time and preserve the tested boundary ownership and order.

### Step 7 — Verify and improve the assistant
**Explanation:** Executing the preplanned tests checks behavior objectively, while rereading only prompts and outputs reveals whether another learner could understand the experience.
**Task:** Predict and run every representative and boundary test, correct and retest mismatches, then improve any unclear prompt, name, comment, or message.
**Checkpoint:** Every branch and boundary behaves as planned, and another learner could understand the assistant's purpose and recommendation.
**Hint:** Record each input, expected branch, and actual output before changing the next test value.

## Starter Code
```python
# Plan and build your own decision assistant.
```

## Completion Criteria
- Explain program planning, numeric input data flow, decision ordering, and test design
- Define one clear assistant purpose with at least three outcomes
- Read valid numeric input with int or float and prepare the comparison value
- Use if/elif/else to print exactly one useful outcome
- Predict and test every branch and all decision boundaries
- Include clear prompts, names, output, and one useful comment

## Tutor Guidance
This consolidation lesson still begins with theory and discussion: complete Steps 1–3 before implementation, but adapt quickly when the learner already demonstrates the concepts. In Step 4, require a coherent learner-owned plan and do not supply the assistant idea or rules. Offer less scaffolding during Steps 5–7 than in earlier lessons, while using read_code and run_code to verify numeric input, calculations, every branch, and boundary tests. Examples may illustrate planning or one isolated mechanism but must not implement the learner's chosen assistant. Call lesson_done only after the practical criteria and essential understanding are evidenced, then celebrate the full ten-lesson progression.
