#include "quantforge/options.hpp"

#include <cmath>
#include <initializer_list>
#include <stdexcept>

using namespace quantforge;

void expect(bool condition,const char* message) {
    if (!condition) {
        throw std::runtime_error(message);
    }
}

int main() {
    EuropeanOption option{.spot=100,.strike=100,.expiry=1,.rate=.05,.volatility=.2};
    const auto call = black_scholes(option);
    expect(std::abs(call-10.450583572185565)<1e-10,"Black-Scholes known case");
    option.is_put=true;
    const auto put=black_scholes(option);
    expect(std::abs(call-put-(100-100*std::exp(-.05)))<1e-12,"put-call parity");
    expect(std::abs(binomial(option,1024)-put)<.003,"tree convergence");
    const auto plain=monte_carlo(option,40000,42,VarianceReduction::plain);
    const auto anti=monte_carlo(option,40000,42,VarianceReduction::antithetic);
    const auto cv=monte_carlo(option,40000,42,VarianceReduction::control);
    expect(plain.payoffs==anti.payoffs && anti.payoffs==cv.payoffs,"unequal payoff budgets");
    expect(anti.standard_error<plain.standard_error && cv.standard_error<plain.standard_error,
           "variance reduction did not improve uncertainty");
    for(auto estimate : {plain,anti,cv}) {
        expect(std::abs(estimate.price-put)<4*estimate.standard_error,"MC convergence");
    }
    EuropeanOption rare{.spot=100,.strike=200,.expiry=1,.rate=0,.volatility=.1};
    const auto rare_estimate=monte_carlo(rare,1000,42,VarianceReduction::plain);
    expect(black_scholes(rare)>0 && rare_estimate.price==0 &&
           !rare_estimate.confidence_low && !rare_estimate.exact,"rare-event interval must be unavailable");
    option.volatility=0;
    expect(black_scholes(option)==0 && binomial(option,16)==0,"zero vol price");
    expect(monte_carlo(option,1024,0,VarianceReduction::plain).standard_error==0,
           "zero volatility uncertainty");
    option.expiry=0;
    option.strike=115;
    expect(black_scholes(option)==15 && binomial(option,16)==15,"expiry intrinsic value");
}
