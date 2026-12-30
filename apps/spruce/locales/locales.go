// Package locales is the app's catalog: its name, the reasons macOS shows when it asks for a folder, and the words every part of the interface shares. nsgo.yaml names it, so its languages are the ones Spruce shows; the other packages keep their own messages in a locales folder beside their code, in the same languages.
//
// Rules for every catalog:
//   - en.yaml is the source; each other language is a file of the same keys. go tool nsgo i18n writes catalog_gen.go, which is committed so that go build works alone.
//   - Keys are lowerCamel: the screen, the element, then its state (uninstallConfirmTitle).
//   - A count is a plural argument. A name, a size, a date or a path is a string argument, already formatted (package format).
//   - A word that is ambiguous alone has a description.
//   - Code asks for a message where it shows it, locales.X(cx, ...) or a Messages value: text kept in a package variable, or read outside a binding, stays in the language of that moment.
package locales

//go:generate go tool nsgo i18n
