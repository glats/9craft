#include <u.h>
#include <libc.h>

int i0 = -100000, i1 = 7, s = 3;
uint u0 = 0xfffffff0u;
vlong v0 = -1234567890123LL, v1 = 1000003;
uvlong w0 = 0xfedcba9876543210ULL;
double d0 = 2.5, d1 = -4.0;

typedef struct Pair Pair;
struct Pair
{
	vlong a;
	int b;
	char c[13];
};
Pair pair = {1LL<<40, -5, "struct copy"};

static void
expect(char *name, vlong got, vlong want)
{
	if(got != want)
		sysfatal("%s: %lld, want %lld", name, got, want);
}

static int
pick(int n)
{
	switch(n){
	case 0: return 11;
	case 1: return 13;
	case 2: return 17;
	case 3: return 19;
	case 4: return 23;
	case 5: return 29;
	case 100: return 31;
	case -100: return 37;
	}
	return -1;
}

static vlong
fact(int n)
{
	return n <= 1 ? 1 : n * fact(n-1);
}

void
main(void)
{
	Pair copy;
	char buf[64];

	expect("int add", i0 + i1, -99993);
	expect("int sub", i0 - i1, -100007);
	expect("int mul", i0 * i1, -700000);
	expect("int div", i0 / i1, -14285);
	expect("int mod", i0 % i1, -5);
	expect("int shift right", i0 >> s, -12500);
	expect("int shift left", i0 << s, -800000);
	expect("uint shift right", u0 >> s, 0x1ffffffe);
	expect("uint div", u0 / i1, 613566754);
	expect("uint mod", u0 % i1, 2);
	expect("vlong add", v0 + v1, -1234566890120LL);
	expect("vlong mul", v0 * v1, -1234571593826670369LL);
	expect("vlong div", v0 / v1, -1234564);
	expect("vlong mod", v0 % v1, -186431);
	expect("vlong shift right", v0 >> s, -154320986266LL);
	expect("vlong shift left", v0 << s, -9876543120984LL);
	expect("uvlong shift right", w0 >> s, 0x1fdb97530eca8642LL);
	expect("uvlong div", w0 / v1, 18364703450382LL);
	expect("uvlong mod", w0 % v1, 713574);
	expect("signed less", i0 < i1, 1);
	expect("unsigned less", u0 < (uint)i1, 0);
	expect("less or equal", i0 <= i0, 1);
	expect("vlong greater", v0 > v1, 0);
	expect("double mul", d0 * d1, -10);
	expect("double to int", d0 + d1, -1);
	expect("double less", d1 < d0, 1);
	expect("switch", pick(i1-2) + pick(100*(s-2)) + pick(-100) + pick(i1), 29+31+37-1);
	expect("recursion", fact(s*5), 1307674368000LL);

	copy = pair;
	expect("struct vlong", copy.a, 1LL<<40);
	expect("struct int", copy.b, -5);
	expect("struct array", strcmp(copy.c, "struct copy"), 0);
	snprint(buf, sizeof buf, "%d %lld %ux %s", i0, v0, u0, copy.c);
	expect("print", strcmp(buf, "-100000 -1234567890123 fffffff0 struct copy"), 0);

	print("toolchain checks passed\n");
	exits(nil);
}
