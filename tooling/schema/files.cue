package vyzorix

// FsEntry.
#FsEntry: {
	name: string
	type: string
	size: int64
	mode: string
	mtime: int64
	secret?: bool
}

// FsList.
#FsList: {
	path: string
	truncated?: bool
	entries: [...#FsEntry]
}

// FsStat.
#FsStat: {
	path: string
	name: string
	type: string
	size: int64
	mode: string
	mtime: int64
	secret?: bool
}

// FsRead.
#FsRead: {
	data: string
	eof: bool
	size: int64
	secret?: bool
}

// FsWriteResult.
#FsWriteResult: {
	written: int64
	size: int64
	mtime: int64
}

// FsCopyResult.
#FsCopyResult: {
	copied: bool
	size: int64
	mtime: int64
}

// FsMkdirResult.
#FsMkdirResult: {
	created: bool
}

// FsRemoveResult.
#FsRemoveResult: {
	removed: bool
}

// FsRenameResult.
#FsRenameResult: {
	renamed: bool
}

// FsPathRequest.
#FsPathRequest: {
	path: string
	recursive?: bool
}

// FsRenameRequest.
#FsRenameRequest: {
	from: string
	to: string
	expectedMtime?: int64
	expectedSize?: int64
	confirm?: bool
}

// FsCopyRequest.
#FsCopyRequest: {
	from: string
	to: string
	overwrite?: bool
	confirm?: bool
}
