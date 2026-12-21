# Manual iPhone test script

For the project owner. Run it on a real iPhone (iOS 18.4 or newer, Safari) against the tunnel from `iphone-tunnel.md`, with seed data only. Use a seed member who organizes a scheduled Meeting. Record what you see for each step; any "Expected" that does not happen is a defect (write a failing automated test before the fix).

| # | Step | Expected |
|---|---|---|
| 1 | Open the tunnel address in Safari | The login page shows, with a banner "Instale o Meet Flow na Tela de Início…" |
| 2 | Tap "Ver como instalar", follow the steps (Share, Add to Home Screen, Add) | The page lists the steps; a Meet Flow icon appears on the Home Screen |
| 3 | Open Meet Flow from the icon | It opens full screen, without the Safari bar; no install banner and no install button |
| 4 | Sign in with a seed member (e-mail, password, authenticator code) | The Home page lists the Organization's Meetings |
| 5 | Open the scheduled Meeting, confirm the recording notice, tap record, allow the microphone | The recording screen shows the elapsed time and a live level; the screen does not dim on its own (Wake Lock) |
| 6 | Speak for 30 seconds | The "uploaded" counter grows about every 5 seconds; no warning shows |
| 7 | Press the side button to lock the screen, wait 30 seconds, unlock | The app shows that recording was interrupted (or still records) and offers to resume. Audio before the lock is kept. Tap resume: recording continues in a new segment |
| 8 | Have someone call the phone (or use another phone); decline or answer, then come back | Same as step 7: a clear interruption message, a way to resume, nothing already recorded lost |
| 9 | Turn on airplane mode while recording; speak 20 seconds; turn it off | While offline the app warns that audio is being kept on the phone and waits; the recording does not stop. After reconnecting the waiting chunks upload and the warning clears |
| 10 | Turn airplane mode on again, speak 15 seconds, tap end recording | The recording ends locally; the app says audio is still waiting to be sent, with a count |
| 11 | Force-close the app (swipe it away), turn airplane mode off, open Meet Flow again | After the session opens, the waiting chunks are sent without any action; the count falls to zero |
| 12 | Open the Meeting | It shows as recorded; play the audio |
| 13 | Listen | All segments play in order and cover the whole recording, including the parts spoken while locked-interrupted-resumed and offline; no gaps beyond the interruptions in steps 7 and 8 |
| 14 | Sign out while chunks are waiting (repeat 10 and tap sign out before reconnecting) | A warning says audio waiting will be deleted and offers to send first |

Also write down, because only a real iPhone can tell: whether the first recorded chunk plays alone, whether Wake Lock held while the Home Screen app was open, the iOS version, and the time each step took.

When done, stop the tunnel and the servers as described in `iphone-tunnel.md`.
