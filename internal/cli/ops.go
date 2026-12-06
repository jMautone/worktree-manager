package cli

// Operations are what a command does, apart from how it is asked and how
// its result is shown, so that a second adapter (the MCP server, the
// dashboard) runs the same code as the command and builds the same
// wt.*.v1 document.
//
// An operation is a method of app named <command>Op. It:
//
//   - takes the directory it runs in and its inputs as arguments: it reads
//     no cobra command and none of the global flags (-C, --json,
//     --dry-run), which the adapter passes when they matter;
//   - returns a result from which the adapter builds the document of its
//     --json or its human output, and an error of the exit-code contract
//     (*Error, or one the adapter maps as the command does);
//   - writes nothing to stdout, and nothing to stderr but warnings, through
//     warn.
//
// Only the commands a second adapter needs have one; the rest keep their
// logic in RunE until one does (ADR 0003, §9).
