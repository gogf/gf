// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// go test *.go -bench=".*"

package gpage_test

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/gpage"
)

func Test_New(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(9, 2, 1, `/user/list?page={.page}`)
		t.Assert(page.TotalSize, 9)
		t.Assert(page.TotalPage, 5)
		t.Assert(page.CurrentPage, 1)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(9, 2, 0, `/user/list?page={.page}`)
		t.Assert(page.TotalSize, 9)
		t.Assert(page.TotalPage, 5)
		t.Assert(page.CurrentPage, 1)
	})
}

func Test_Basic(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(9, 2, 1, `/user/list?page={.page}`)
		t.Assert(page.NextPage(), `<a class="GPageLink" href="/user/list?page=2" title="">&gt;</a>`)
		t.Assert(page.PrevPage(), `<span class="GPageSpan"><</span>`)
		t.Assert(page.FirstPage(), `<span class="GPageSpan">|<</span>`)
		t.Assert(page.LastPage(), `<a class="GPageLink" href="/user/list?page=5" title="">&gt;|</a>`)
		t.Assert(page.PageBar(), `<span class="GPageSpan">1</span><a class="GPageLink" href="/user/list?page=2" title="2">2</a><a class="GPageLink" href="/user/list?page=3" title="3">3</a><a class="GPageLink" href="/user/list?page=4" title="4">4</a><a class="GPageLink" href="/user/list?page=5" title="5">5</a>`)
	})

	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(9, 2, 3, `/user/list?page={.page}`)
		t.Assert(page.NextPage(), `<a class="GPageLink" href="/user/list?page=4" title="">&gt;</a>`)
		t.Assert(page.PrevPage(), `<a class="GPageLink" href="/user/list?page=2" title="">&lt;</a>`)
		t.Assert(page.FirstPage(), `<a class="GPageLink" href="/user/list?page=1" title="">|&lt;</a>`)
		t.Assert(page.LastPage(), `<a class="GPageLink" href="/user/list?page=5" title="">&gt;|</a>`)
		t.Assert(page.PageBar(), `<a class="GPageLink" href="/user/list?page=1" title="1">1</a><a class="GPageLink" href="/user/list?page=2" title="2">2</a><span class="GPageSpan">3</span><a class="GPageLink" href="/user/list?page=4" title="4">4</a><a class="GPageLink" href="/user/list?page=5" title="5">5</a>`)
	})

	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(9, 2, 5, `/user/list?page={.page}`)
		t.Assert(page.NextPage(), `<span class="GPageSpan">></span>`)
		t.Assert(page.PrevPage(), `<a class="GPageLink" href="/user/list?page=4" title="">&lt;</a>`)
		t.Assert(page.FirstPage(), `<a class="GPageLink" href="/user/list?page=1" title="">|&lt;</a>`)
		t.Assert(page.LastPage(), `<span class="GPageSpan">>|</span>`)
		t.Assert(page.PageBar(), `<a class="GPageLink" href="/user/list?page=1" title="1">1</a><a class="GPageLink" href="/user/list?page=2" title="2">2</a><a class="GPageLink" href="/user/list?page=3" title="3">3</a><a class="GPageLink" href="/user/list?page=4" title="4">4</a><span class="GPageSpan">5</span>`)
	})
}

func Test_CustomTag(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list/{.page}`)
		page.PrevPageTag = "《"
		page.NextPageTag = "》"
		page.FirstPageTag = "|《"
		page.LastPageTag = "》|"
		page.PrevBarTag = "《《"
		page.NextBarTag = "》》"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="/user/list/3" title="">》</a>`)
		t.Assert(page.PrevPage(), `<a class="GPageLink" href="/user/list/1" title="">《</a>`)
		t.Assert(page.FirstPage(), `<a class="GPageLink" href="/user/list/1" title="">|《</a>`)
		t.Assert(page.LastPage(), `<a class="GPageLink" href="/user/list/5" title="">》|</a>`)
		t.Assert(page.PageBar(), `<a class="GPageLink" href="/user/list/1" title="1">1</a><span class="GPageSpan">2</span><a class="GPageLink" href="/user/list/3" title="3">3</a><a class="GPageLink" href="/user/list/4" title="4">4</a><a class="GPageLink" href="/user/list/5" title="5">5</a>`)
	})
}

func Test_CustomStyle(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list/{.page}`)
		page.LinkStyle = "MyPageLink"
		page.SpanStyle = "MyPageSpan"
		page.SelectStyle = "MyPageSelect"
		t.Assert(page.NextPage(), `<a class="MyPageLink" href="/user/list/3" title="">&gt;</a>`)
		t.Assert(page.PrevPage(), `<a class="MyPageLink" href="/user/list/1" title="">&lt;</a>`)
		t.Assert(page.FirstPage(), `<a class="MyPageLink" href="/user/list/1" title="">|&lt;</a>`)
		t.Assert(page.LastPage(), `<a class="MyPageLink" href="/user/list/5" title="">&gt;|</a>`)
		t.Assert(page.PageBar(), `<a class="MyPageLink" href="/user/list/1" title="1">1</a><span class="MyPageSpan">2</span><a class="MyPageLink" href="/user/list/3" title="3">3</a><a class="MyPageLink" href="/user/list/4" title="4">4</a><a class="MyPageLink" href="/user/list/5" title="5">5</a>`)
		t.Assert(page.SelectBar(), `<select name="MyPageSelect" onchange="window.location.href=this.value"><option value="/user/list/1">1</option><option value="/user/list/2" selected>2</option><option value="/user/list/3">3</option><option value="/user/list/4">4</option><option value="/user/list/5">5</option></select>`)
	})
}

func Test_Ajax(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list/{.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="">&gt;</a>`)
		t.Assert(page.PrevPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">&lt;</a>`)
		t.Assert(page.FirstPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">|&lt;</a>`)
		t.Assert(page.LastPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="">&gt;|</a>`)
		t.Assert(page.PageBar(), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="1">1</a><span class="GPageSpan">2</span><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="3">3</a><a class="GPageLink" href="javascript:LoadPage('/user/list/4')" title="4">4</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="5">5</a>`)
	})
}

func Test_Ajax_JavaScriptEscaping(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list?kw='x&page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list?kw=\&#39;x&amp;page=3')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list?a="b<c&page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/user/list?a=\&#34;b\x3cc&amp;page=3')" title="">&gt;</a>`)
	})
}

func Test_Ajax_PercentEscaping(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/list?kw=x%27%29%2Cpwn%28%29%2C%28%27&page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/list?kw=x%2527%2529%252Cpwn%2528%2529%252C%2528%2527&amp;page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/w/%5C'),pwn()//x?page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/%255C\&#39;),pwn()//x?page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/list?a=1&b=%25zz&c=50%25&page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/list?a=1&amp;b=%2525zz&amp;c=50%2525&amp;page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(30, 10, 2, `/list?kw=%27&page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.PageBar(), `<a class="GPageLink" href="javascript:LoadPage('/list?kw=%2527&amp;page=1')" title="1">1</a><span class="GPageSpan">2</span><a class="GPageLink" href="javascript:LoadPage('/list?kw=%2527&amp;page=3')" title="3">3</a>`)
	})
}

func Test_Ajax_JavaScriptEscaping_Characters(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/w/a\b?page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/a\\b?page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, "/w/a\nb\rc?page={.page}")
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/a\nb\rc?page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/w/<x>?page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/\x3cx\x3e?page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, "/w/a\u2028b\u2029c?page={.page}")
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/a\u2028b\u2029c?page=2')" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/w/"x"?page={.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.NextPage(), `<a class="GPageLink" href="javascript:LoadPage('/w/\&#34;x\&#34;?page=2')" title="">&gt;</a>`)
	})
}

func Test_NonAjax_Escaping(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/list?kw=x%27%29%2Cpwn%28%29%2C%28%27&page={.page}`)
		t.Assert(page.NextPage(), `<a class="GPageLink" href="/list?kw=x%27%29%2Cpwn%28%29%2C%28%27&amp;page=2" title="">&gt;</a>`)
		t.Assert(page.GetUrl(2), `/list?kw=x%27%29%2Cpwn%28%29%2C%28%27&amp;page=2`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(50, 10, 1, `/w/%5C'),pwn()//x?page={.page}`)
		t.Assert(page.NextPage(), `<a class="GPageLink" href="/w/%5C&#39;),pwn()//x?page=2" title="">&gt;</a>`)
	})
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(20, 10, 1, "/w/a\\b\"<x>\nc\u2028?k=50%25&page={.page}")
		t.Assert(page.NextPage(), "<a class=\"GPageLink\" href=\"/w/a\\b&#34;&lt;x&gt;\nc\u2028?k=50%25&amp;page=2\" title=\"\">&gt;</a>")
		t.Assert(page.SelectBar(), "<select name=\"GPageSelect\" onchange=\"window.location.href=this.value\"><option value=\"/w/a\\b&#34;&lt;x&gt;\nc\u2028?k=50%25&amp;page=1\" selected>1</option><option value=\"/w/a\\b&#34;&lt;x&gt;\nc\u2028?k=50%25&amp;page=2\">2</option></select>")
	})
}

func Test_PredefinedContent(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		page := gpage.New(5, 1, 2, `/user/list/{.page}`)
		page.AjaxActionName = "LoadPage"
		t.Assert(page.GetContent(1), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">上一页</a> <span class="current">2</span> <a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="">下一页</a>`)
		t.Assert(page.GetContent(2), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">首页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">&lt;&lt;上一页</a><span class="current">[第 2 页]</span><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="">下一页&gt;&gt;</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="">尾页</a>第<select name="GPageSelect" onchange="window.location.href=this.value"><option value="/user/list/1">1</option><option value="/user/list/2" selected>2</option><option value="/user/list/3">3</option><option value="/user/list/4">4</option><option value="/user/list/5">5</option></select>页`)
		t.Assert(page.GetContent(3), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">首页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">上一页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="1">1</a><span class="GPageSpan">2</span><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="3">3</a><a class="GPageLink" href="javascript:LoadPage('/user/list/4')" title="4">4</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="5">5</a><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="">下一页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="">尾页</a><span>当前页 2/5</span> <span>共 5 条</span>`)
		t.Assert(page.GetContent(4), `<a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">首页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="">上一页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/1')" title="1">1</a><span class="GPageSpan">2</span><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="3">3</a><a class="GPageLink" href="javascript:LoadPage('/user/list/4')" title="4">4</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="5">5</a><a class="GPageLink" href="javascript:LoadPage('/user/list/3')" title="">下一页</a><a class="GPageLink" href="javascript:LoadPage('/user/list/5')" title="">尾页</a>`)
		t.Assert(page.GetContent(5), ``)
	})
}
