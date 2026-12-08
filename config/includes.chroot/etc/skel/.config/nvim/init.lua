-- ApeOS — Neovim Configuration ("Dusk Gibbon")
vim.opt.number = true
vim.opt.relativenumber = true
vim.opt.mouse = "a"
vim.opt.clipboard = "unnamedplus"
vim.opt.expandtab = true
vim.opt.shiftwidth = 4
vim.opt.tabstop = 4
vim.opt.smartindent = true
vim.opt.ignorecase = true
vim.opt.smartcase = true
vim.opt.cursorline = true
vim.opt.termguicolors = true
vim.opt.signcolumn = "yes"
vim.opt.scrolloff = 6
vim.opt.updatetime = 250

-- Palette Dusk Gibbon (transparent sur Kitty)
local hl = vim.api.nvim_set_hl
hl(0, "Normal",         { fg = "#f3ece7", bg = "NONE" })
hl(0, "NormalFloat",    { fg = "#f3ece7", bg = "#1d1822" })
hl(0, "FloatBorder",    { fg = "#be7ef2", bg = "#1d1822" })
hl(0, "CursorLine",     { bg = "#1d1822" })
hl(0, "CursorLineNr",   { fg = "#ff7a3d", bold = true })
hl(0, "LineNr",         { fg = "#6b5e73" })
hl(0, "Visual",         { bg = "#2f2738" })
hl(0, "Search",         { fg = "#131016", bg = "#ff7a3d" })
hl(0, "StatusLine",     { fg = "#f3ece7", bg = "#1d1822" })
hl(0, "StatusLineNC",   { fg = "#9e919b", bg = "#131016" })
hl(0, "Comment",        { fg = "#9e919b", italic = true })
hl(0, "Keyword",        { fg = "#be7ef2", bold = true })
hl(0, "Function",       { fg = "#ff7a3d" })
hl(0, "String",         { fg = "#7bc496" })
hl(0, "Constant",       { fg = "#f5a97f" })
hl(0, "Type",           { fg = "#be7ef2" })
hl(0, "Error",          { fg = "#f25f5c", bold = true })

-- Raccourcis ergonomiques (zéro plugin)
vim.g.mapleader = " "
local map = vim.keymap.set
map("n", "<Esc>", "<cmd>nohlsearch<CR>", { silent = true })
map("n", "<leader>w", "<cmd>w<CR>", { silent = true })
map("n", "<leader>q", "<cmd>q<CR>", { silent = true })
map("n", "<C-h>", "<C-w>h", { silent = true })
map("n", "<C-j>", "<C-w>j", { silent = true })
map("n", "<C-k>", "<C-w>k", { silent = true })
map("n", "<C-l>", "<C-w>l", { silent = true })
map("v", "J", ":m '>+1<CR>gv=gv", { silent = true })
map("v", "K", ":m '<-2<CR>gv=gv", { silent = true })
