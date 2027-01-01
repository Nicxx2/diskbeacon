# Optional sounds for ntfy on Android

Use this if you want different sounds for different ntfy subscriptions. The phone handles the sound. DiskBeacon and its stack stay unchanged. The same project works with other ntfy publishers.

**Experimental.** The project has offline routing tests. Check import, permissions, playback and quiet hours on your own Android version before relying on it. Keep critical alarms independent.

## Set it up

1. Back up Tasker. Download [ntfy_Sound_Manager.prj.xml](../extras/ntfy_Sound_Manager.prj.xml) and keep the filename. In Tasker, long-press a project tab at the bottom, choose **Import Project** and select the file. Keep the new profiles off during setup. This is a separate project, so you can keep your existing tasks.
2. Subscribe to the topics in ntfy. In **Settings**, enable **Broadcast messages** only if you trust the apps on this phone. Other apps can receive message content, and broadcasts can be imitated. This project plays sounds only. Never use a broadcast as authorization.
3. In **ntfy Sounds → Tasks**, open **Manage ntfy Sounds** and tap ▶. Choose **0** for a new group or enter its listed number to edit. Use **1** or **2** for a built-in tone, **3** to pick a short local file, **4** to type a path, or **6** to remove a group.
4. Choose a short unique name, the server URL and one or more exact, comma-separated topic names. Use the subscription name, including capital letters. A display label may differ. Never enter a token, username or password. A server and topic can appear in only one group. Repeat for other groups or servers.
5. Choose when alerts can sound. Listen to the preview at a comfortable media volume, then type **SAVE**. Cancel to leave the previous settings alone. Run the task again to edit or remove a group. Saving clears pending morning reminders and the short repeat filter.
6. Turn on **ntfy • Topic sound**. Enable **ntfy • Morning reminder** only if you chose option 3 for quiet hours. Apply changes in Tasker. Disable older profiles that respond to the same alerts before testing.

## Quiet hours

| Option | What happens on the phone |
| --- | --- |
| 1 | Play at any hour. |
| 2 | Stay silent from 22:00 until 08:10 local time. This is the default. |
| 3 | Same quiet hours, with one soft beep at 08:10 if any group using this option received overnight alerts. |

The morning profile is a separate timer inside the same project. Missed reminders expire after ten minutes. Tasker and Android can delay or discard broadcasts and alarms, particularly after restarts, clock changes or battery restrictions. A sound group coalesces alerts within five seconds. There is no message history in the project.

## Test without duplicate sounds

In ntfy, open the subscription, enable **Custom notification settings** and set each of its Android priority categories to **Silent**. Leave notifications allowed. Muting the subscription itself can also silence the Tasker route. Check that alerts for unrelated topics keep their previous behavior.

Send one test from **Connections** on a topic you control. Check the right sound, another topic, an unlisted topic and a muted topic. Test the overnight and morning behavior before relying on it. Keep your phone’s quiet settings until you have verified both.

No sound? Check media volume, notification permissions, Tasker background access and the exact server and topic. Re-select a moved file. If the file picker is unavailable, try a built-in tone or an accessible local audio path. An unreadable file can leave the task silent. Playback uses the media stream and never changes phone volume or Do Not Disturb.

The project has no account, tokens, topics, recordings or network actions. After setup, Tasker stores your choices locally in **%NsRoutes**, recent timing in **%NsRecent** and the reminder time in **%NsDue**. Protect exports and backups. To remove the project, disable its profiles, delete the project, clear those three variables and restore the notification categories. Disable broadcasts if nothing else needs them.
