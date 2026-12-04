" Render Markdown formatting in Vim while leaving the file editable.
let g:markdown_syntax_conceal = 1
filetype plugin indent on
syntax on
augroup PortfolioMarkdown
  autocmd!
  autocmd FileType markdown setlocal wrap linebreak conceallevel=2 concealcursor=nc
  autocmd Syntax markdown syntax match markdownHeadingMarker /^\s*#\{1,6}\s\+/ conceal containedin=ALL
  autocmd FileType markdown highlight default link markdownHeadingMarker Conceal
augroup END
