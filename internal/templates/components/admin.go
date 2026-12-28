package components

import (
	"fmt"

	"github.com/a-h/templ"
)

func EditorScrollJS(editorID string) templ.ComponentScript {
	return templ.JSUnsafeFuncCall(fmt.Sprintf("if (window.innerWidth < 1024) document.getElementById('%s').scrollIntoView({ behavior: 'smooth', block: 'start' })", editorID))
}

const (
	PrimaryButtonClass   = "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md bg-red-600 px-3 py-1.5 text-sm/6 font-semibold text-white shadow-xs transition-colors hover:bg-red-500 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-red-600 disabled:cursor-not-allowed disabled:opacity-50"
	SecondaryButtonClass = "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md border border-stone-300 bg-white px-3 py-1.5 text-sm/6 font-medium text-neutral-700 transition-colors hover:border-red-300 hover:bg-stone-50 hover:text-red-700 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-red-600 disabled:cursor-not-allowed disabled:opacity-50"

	AdminFieldInputClass  = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-neutral-900 outline-1 -outline-offset-1 outline-stone-300 placeholder:text-neutral-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"
	AdminFieldSelectClass = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-neutral-900 outline-1 -outline-offset-1 outline-stone-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"

	GroupMemberInputClass  = "block min-w-0 rounded-md bg-white px-2 py-1 text-xs text-neutral-900 outline-1 -outline-offset-1 outline-stone-300 placeholder:text-neutral-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
	GroupMemberSelectClass = "block rounded-md bg-white px-2 py-1 text-xs text-neutral-900 outline-1 -outline-offset-1 outline-stone-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
)
