package components

import (
	"fmt"

	"github.com/a-h/templ"
)

func EditorScrollJS(editorID string) templ.ComponentScript {
	return templ.JSUnsafeFuncCall(fmt.Sprintf("if (window.innerWidth < 1024) document.getElementById('%s').scrollIntoView({ behavior: 'smooth', block: 'start' })", editorID))
}

const (
	AdminFieldInputClass  = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-gray-900 outline-1 -outline-offset-1 outline-gray-300 placeholder:text-gray-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"
	AdminFieldSelectClass = "mt-1 block w-full rounded-md bg-white px-3 py-1.5 text-base text-gray-900 outline-1 -outline-offset-1 outline-gray-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600 sm:text-sm/6"

	GroupMemberInputClass  = "block min-w-0 rounded-md bg-white px-2 py-1 text-xs text-gray-900 outline-1 -outline-offset-1 outline-gray-300 placeholder:text-gray-400 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
	GroupMemberSelectClass = "block rounded-md bg-white px-2 py-1 text-xs text-gray-900 outline-1 -outline-offset-1 outline-gray-300 focus:outline-2 focus:-outline-offset-2 focus:outline-red-600"
)
