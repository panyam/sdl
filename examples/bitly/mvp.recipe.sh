#!/usr/bin/env bash
# Bitly MVP Demo Script
# One app server in front of one database with a hash index.
# Generators and metrics are declared in mvp.sdl — this recipe handles dynamic scenarios.
#
# SDL system block provides:
#   generator("baseline", arch.app.Shorten, rate(5))
#   metric("shorten_latency", arch.app.Shorten, "latency", "p90", 1s)
#   metric("redirect_latency", arch.app.Redirect, "latency", "p90", 1s)

function execWithConfirm() {
  msg=$1; shift
  cmd=$1; shift
  args=$*
  echo ""
  echo "    >    $cmd $args"
  echo ""
  echo "$msg ... Press enter to continue"
  if [ "$START_PROMPTING" == "true" ]; then
    read
  fi
  $cmd $args
}

# Waits for enter only when START_PROMPTING=true
function pause() {
  if [ "$START_PROMPTING" == "true" ]; then
    read
  fi
}

echo "=== Bitly MVP Demo - one app server, one database ==="
execWithConfirm "Loading the Bitly system" sdl load examples/bitly/mvp.sdl
execWithConfirm "Activate the Bitly system" sdl use Bitly
execWithConfirm "Start the generators declared in the system" sdl gen start

echo ""
echo "=== Baseline: 5 shortens per second ==="
echo "Press enter to add redirect traffic..."
pause

echo "=== Redirects outnumber shortens ==="
execWithConfirm "Adding 50 redirects per second" sdl gen add redirects arch.app.Redirect 50
execWithConfirm "Showing the latency metrics" sdl metrics list

echo ""
echo "Press enter for a launch spike..."
pause

echo "=== Launch spike: 20 shortens, 200 redirects per second ==="
execWithConfirm "Raising shortens to 20 RPS" sdl gen update baseline 20
execWithConfirm "Raising redirects to 200 RPS" sdl gen update redirects 200
execWithConfirm "Showing the latency metrics" sdl metrics list

echo ""
echo "Press enter to see what hash collisions cost..."
pause

echo "=== More hash collisions ==="
execWithConfirm "Raising average overflow reads from 0.2 to 2" sdl set arch.db.itemsById.AvgOverflowReads 2
execWithConfirm "Showing redirect latency" sdl metrics query redirect_latency --duration 10s
execWithConfirm "Restoring average overflow reads" sdl set arch.db.itemsById.AvgOverflowReads 0.2

echo ""
echo "=== Wrapping up ==="
execWithConfirm "Stopping all generators" sdl gen stop
