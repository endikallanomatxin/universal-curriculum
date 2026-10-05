# Implementation

This directory documents the current implementation of Universal Curriculum.
These documents describe mechanisms that may evolve without changing the
product specification.

- [Go package dependencies](package-dependencies.md)
- [Curriculum publishing](curriculum-publishing.md)
- [Experimental API](api.md)
- [Graph navigation](graph-navigation.md)
- [Learning paths](learning-paths.md)
- [Browser sessions](sessions.md)
- [Model Context Protocol](mcp.md)
- [Pane layout and transitions](pane-layout-and-transitions.md)
- [Unit content](unit-content.md)
- [Web interactions](web-interactions.md)

Local passwords require at least 10 Unicode code points and at most 72 UTF-8
bytes, matching bcrypt's input limit. The minimum applies when setting a
password; existing credentials remain usable at login.
