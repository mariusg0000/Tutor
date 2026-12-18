<!--
WHAT: Defines the learner-language contract used by Tutor when giving code guidance.
HOW: Describe only syntax and capabilities enforced by the browser-owned interpreter.
-->

# Learner-language reference

The learner language is a restricted Python-like subset. Suggest only syntax and behavior
described here; do not claim full Python support.

## Values, expressions, and sequential statements

- Numbers are finite decimal or exponent-form numbers. Strings support `\n`, `\r`, `\t`,
  `\\`, `\'`, and `\"`. Booleans are `True` and `False`; identifiers are case-sensitive
  ASCII names. `#` starts a comment. Indentation uses four spaces, never tabs.
- Parentheses, unary `not`, `+`, `-`, arithmetic `*`, `/`, `//`, `%`, `+`, `-`, comparisons,
  short-circuit `and` and `or` are supported. `+` combines two numbers or two strings.
- Simple assignment, `print(...)`, `if`/`elif`/`else`, `while`, and
  `for name in range(stop)`, `range(start, stop)`, or `range(start, stop, step)` are supported.
  Range arguments are integers, stop is exclusive, negative steps work, and step zero fails.
- Input is assignment-only: `input([prompt])`, `int(input([prompt]))`,
  `float(input([prompt]))`, and `str(input([prompt]))`.
- Assign `key_pressed("space")` to a boolean variable before testing it, for example
  `space_down = key_pressed("space")` followed by `if space_down:`. The supported names are
  `left`, `right`, `up`, `down`, `space`, `enter`, `escape`, one letter, or one digit; keys are
  read while the graphics surface is focused. This is a restricted key query, not a general
  polling or callback API.

## Graphics, sprites, and assets

There is one retained 800×450 logical graphics canvas, with y-up coordinates. Supported drawing
statements are `clear([color])`, `line(x1, y1, x2, y2[, color[, width]])`,
`rectangle(x, y, width, height[, color[, filled]])`,
`circle(x, y, radius[, color[, filled]])`, and
`ellipse(x, y, radius_x, radius_y[, color[, filled]])`. Clear defaults to white; drawing defaults
radii must be positive; line width is at most 100.

`Sprite("path.png")` loads an uploaded image asset and creates a sprite centered at (400, 225).
Assets are referenced by their approved asset path, not by arbitrary URL or filesystem path.
Sprite properties are `center_x`, `center_y`, `angle`, `scale`, `alpha`, and `visible`;
`sprite.remove()` removes it. Width and height are not learner-readable properties. There is no
`draggable` property. `on_drag(sprite)` registers interaction with a named live sprite.

A sprite position is never clamped or wrapped: when `center_x` or `center_y` leaves the 800x450
surface, the sprite is no longer drawn, and the workspace reports that the sprite left the screen.
Tell the learner that the sprite went off the screen rather than guessing that the program is
broken, and let the learner decide how to bring it back, for example:

```python
if cat.center_x < 40:
    cat.center_x = 760
```

Never move a sprite for the learner and never silently correct a position the learner chose.

## Learner audio

Audio statements use paths to uploaded audio assets, for example:

```python
play("music.mp3")
play_loop("music.mp3", 0.4)
stop_sound()
```

`play(path[, volume])` and `play_loop(path[, volume])` require an approved audio asset path.
Volume defaults to `1` and must be between `0` and `1`, inclusive. There is one learner sound
channel: starting another sound replaces the previous sound; `stop_sound()` stops it. Non-looping
sound does not keep a completed sequential program alive and may finish after the code completes.
A still-active loop keeps the session waiting until it is stopped or execution is stopped. Sound
is separate from Tutor speech. A playback error is reported as a runtime failure. Stop, new Run,
project change, error, and workspace close stop learner playback.

## Interactive events

An optional `events:` section can appear once, at the end of the program, after all sequential
initialization. It may contain at most one `on_click:` and at most one `on_drag(spriteName):` per
sprite variable. Handler bodies use ordinary indented statements. Do not put sequential code,
nested handler declarations, or another `events:` section after/in handlers.

```python
ball = Sprite("ball.png")

events:
    on_click:
        print(click_x, click_y)
    on_drag(ball):
        ball.center_x = drag_x
        ball.center_y = drag_y
```

`click_x`/`click_y` are the click's logical y-up canvas coordinates. `drag_x`/`drag_y` are the
proposed sprite center after preserving where the pointer grabbed the sprite; they exist only in
the matching handler context and cannot be assigned. A drag handler must refer to a live sprite
created during initialization. Dragging does not automatically move the sprite: assign its
`center_x` and/or `center_y` explicitly as in the example. The topmost visible, nontransparent
sprite under the pointer is tested first; a lower eligible sprite is not selected through a
topmost ineligible sprite. Clicks are reported only when no drag gesture is active.

After initialization, an event program remains active until Stop. Pause holds events and freezes
handler execution; Step advances one statement, and Step while event-idle waits for an event and
then advances one handler statement. Tutor-run code is not allowed to autoplay learner audio; its
first event-idle state is reported to Tutor as waiting for a graphics interaction while the learner
program remains active.

## Limits and exclusions

The interpreter bounds source to 200,000 characters, statements to 100,000 per sequential run and
per event handler, retained output to 100,000 characters, strings to 100,000 characters, nesting to
64, graphics commands to 10,000, pending clicks to 32, and drag input by coalescing pending moves.
Sleep is limited to 60 seconds. There are no lists/collections, user `def` functions or classes,
imports/packages, exceptions, comprehensions, augmented assignment, `break`, `continue`, general
conversions, arbitrary calls, graphics text, timers, or unrestricted browser, DOM, host, network,
filesystem, process, or native access. Execution stays in the browser worker; learner code is not
sent to or run by the server.
