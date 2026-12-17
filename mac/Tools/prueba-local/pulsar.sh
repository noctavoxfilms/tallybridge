#!/bin/bash
# pulsar.sh <pid> <value|title|name|description> <texto con que empieza> [n.º de ventana, por omisión todas]
osascript - "$@" <<'OSA'
on run argv
  set thePid to (item 1 of argv) as integer
  set campo to item 2 of argv
  set prefijo to item 3 of argv
  tell application "System Events"
    set p to first process whose unix id is thePid
    set frontmost of p to true
    set nw to count of windows of p
    repeat with i from 1 to nw
      set els to entire contents of window i of p
      repeat with e in els
        try
          set r to role of e
          if r is "AXButton" or r is "AXCheckBox" or r is "AXRadioButton" then
            if campo is "value" then set v to value of e
            if campo is "title" then set v to title of e
            if campo is "name" then set v to name of e
            if campo is "description" then set v to description of e
            if v is not missing value then
              if (v as text) starts with prefijo then
                perform action "AXPress" of e
                return "pulsado: " & (v as text)
              end if
            end if
          end if
        end try
      end repeat
    end repeat
  end tell
  return "no encontrado: " & prefijo
end run
OSA
