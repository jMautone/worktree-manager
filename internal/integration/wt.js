// Written by "wt agent install opencode"; "wt agent uninstall opencode"
// deletes it. It tells wt whether opencode is working or waiting, so that
// "wt list" shows it, by running git-wt from the PATH. A failure is ignored.
export const WtPlugin = async ({ $, directory }) => {
  const hook = async (event, id) => {
    const input = JSON.stringify({ session_id: id ?? "", cwd: directory })
    try {
      await $`git-wt agent hook opencode ${event} < ${new Response(input)}`.quiet().nothrow()
    } catch {}
  }
  return {
    event: async ({ event }) => {
      if (event.type === "session.created") await hook("start", event.properties?.info?.id)
      if (event.type === "session.idle") await hook("stop", event.properties?.sessionID)
    },
    "chat.message": async (input) => {
      await hook("prompt", input?.sessionID)
    },
  }
}
